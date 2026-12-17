/**
 * Web half of the whale-office bundle. The visual office now lives in a
 * separate always-on-top desktop-pet window outside DSH, so this half only
 * publishes the live Session table to the localhost bridge and relays "open
 * Session" clicks from the pet back into the DSH workspace.
 */
window.__ModuleLoader__.load({
  id: '@local/dsh-whale-office',
  factory() {
    const NS = 'whale-office';
    const PORTS = Array.from({ length: 14 }, (_, index) => 39527 + index);
    const PRIORITY = { approval: 0, question: 1, waiting: 2, running: 3, failed: 4, done: 4, idle: 5 };

    function classifySession(entry, status) {
      if (status) {
        const pending = status.pendingInteraction;
        if (pending) {
          if (pending.kind === 'approval') return 'approval';
          if (pending.kind === 'question') return 'question';
          return 'waiting';
        }
        if (typeof status.running === 'boolean') {
          if (status.running) return 'running';
        } else if (entry.running === true) {
          return 'running';
        }
        if (status.completionUnread === true) {
          return status.completionFailed === true ? 'failed' : 'done';
        }
        return 'idle';
      }
      return entry.running === true ? 'running' : 'idle';
    }

    function readStatus(statusSnap, id) {
      if (!statusSnap) return undefined;
      if (typeof statusSnap.get === 'function') return statusSnap.get(id);
      return statusSnap[id];
    }

    function classifySubagent(entry, status) {
      if (status) {
        if (status.pendingInteraction) return 'waiting_approval';
        if (typeof status.running === 'boolean') {
          if (status.running) return 'typing';
        } else if (entry.running === true) {
          return 'typing';
        }
        // A finished sub-agent has left its desk: no napping baby whales.
        // Only running or waiting-for-approval children stay in the payload.
        return null;
      }
      return entry.running === true ? 'typing' : null;
    }

    function buildRankedSessions(sessionSnap, workspaceSnap, statusSnap) {
      const byId = sessionSnap && sessionSnap.byId && typeof sessionSnap.byId === 'object' ? sessionSnap.byId : {};
      const ids = sessionSnap && Array.isArray(sessionSnap.ids) ? sessionSnap.ids : Object.keys(byId);
      const archivedList = workspaceSnap && Array.isArray(workspaceSnap.archivedSessionIds) ? workspaceSnap.archivedSessionIds : [];
      const archived = new Set(archivedList);
      const out = [];
      const subByParent = new Map();
      for (let i = 0; i < ids.length; i++) {
        const id = ids[i];
        const entry = byId[id];
        if (!entry || typeof entry !== 'object') continue;
        if (entry.origin === 'subagent') {
          if (archived.has(id)) continue;
          if (entry.blank === true) continue;
          const parentId = typeof entry.parentId === 'string'
            ? entry.parentId
            : (typeof entry.parentSessionId === 'string' ? entry.parentSessionId : '');
          if (!parentId) continue;
          const subState = classifySubagent(entry, readStatus(statusSnap, id));
          if (!subState) continue;
          if (!subByParent.has(parentId)) subByParent.set(parentId, []);
          subByParent.get(parentId).push({
            id,
            state: subState,
            updatedAt: typeof entry.updatedAt === 'number' && Number.isFinite(entry.updatedAt) ? entry.updatedAt : 0,
          });
          continue;
        }
        if (archived.has(id)) continue;
        if (entry.blank === true) continue;
        const rawTitle = typeof entry.title === 'string' ? entry.title.trim() : '';
        const display = typeof entry.displayTitle === 'string' ? entry.displayTitle.trim() : '';
        const title = rawTitle || (display && display !== id ? display : '');
        const status = readStatus(statusSnap, id);
        const state = classifySession(entry, status);
        out.push({
          id,
          title,
          state,
          updatedAt: typeof entry.updatedAt === 'number' && Number.isFinite(entry.updatedAt) ? entry.updatedAt : 0,
        });
      }
      out.sort((a, b) => (
        PRIORITY[a.state] - PRIORITY[b.state]
        || b.updatedAt - a.updatedAt
        || (a.id < b.id ? -1 : a.id > b.id ? 1 : 0)
      ));
      for (const item of out) {
        const kids = subByParent.get(item.id);
        if (kids && kids.length) {
          // Stable id order so a newcomer never reshuffles occupied slots.
          kids.sort((a, b) => (a.id < b.id ? -1 : a.id > b.id ? 1 : 0));
          item.subagents = kids.slice(0, 4).map(kid => ({ id: kid.id, state: kid.state }));
        }
      }
      return out;
    }

    function isEditableElement(element) {
      if (!element || element.nodeType !== 1) return false;
      const tag = element.tagName;
      if (tag === 'TEXTAREA') return true;
      if (tag === 'INPUT') {
        const type = String(element.getAttribute('type') || 'text').toLowerCase();
        return type !== 'button' && type !== 'checkbox' && type !== 'radio' && type !== 'file'
          && type !== 'range' && type !== 'color' && type !== 'submit' && type !== 'reset' && type !== 'hidden';
      }
      return element.isContentEditable === true;
    }

    function inputFocused() {
      if (typeof document === 'undefined') return false;
      const focused = typeof document.hasFocus === 'function' ? document.hasFocus() : true;
      return focused && isEditableElement(document.activeElement);
    }

    const inject = ['sessions', 'workspaces', 'uiWorkspace', 'uiSession', 'uiSession.sessionStatus'];

    function apply(ctx) {
      ctx.effect(() => {
        let disposed = false;
        let bridgeBase = null;
        let source = null;
        let discovering = false;
        let lastPublished = 0;

        const connectEvents = base => {
          if (source) {
            try { source.close() } catch { /* already closed */ }
            source = null;
          }
          if (typeof EventSource !== 'function') return;
          const next = new EventSource(`${base}/events`);
          next.addEventListener('whale-open', event => {
            try {
              const data = JSON.parse(event.data);
              if (data && typeof data.id === 'string' && data.id.length > 0) {
                ctx.uiWorkspace.openSession(data.id);
              }
            } catch (error) {
              console.warn('[whale-office] invalid open event', error);
            }
          });
          next.onerror = () => { /* EventSource reconnects on its own */ };
          source = next;
        };

        const discover = async () => {
          if (disposed || discovering) return;
          discovering = true;
          try {
            for (const port of PORTS) {
              if (disposed) return;
              const base = `http://127.0.0.1:${port}`;
              try {
                const response = await fetch(`${base}/health`, { cache: 'no-store' });
                if (!response.ok) continue;
                const info = await response.json();
                if (!info || info.service !== 'dsh-whale-pet') continue;
                if (bridgeBase !== base || !source || source.readyState === 2) {
                  bridgeBase = base;
                  connectEvents(base);
                }
                await publish();
                return;
              } catch {
                /* this port is not the bridge */
              }
            }
          } finally {
            discovering = false;
          }
        };

        const publish = async () => {
          if (disposed || !bridgeBase) return;
          try {
            const sessions = buildRankedSessions(
              ctx.sessions.list.getSnapshot(),
              ctx.workspaces.list.getSnapshot(),
              ctx.uiSession.sessionStatus.getSnapshot(),
            ).map(item => ({
              id: item.id,
              title: item.title,
              state: item.state,
              updatedAt: item.updatedAt,
              ...(item.subagents && item.subagents.length ? { subagents: item.subagents } : {}),
            }));
            lastPublished = Date.now();
            const response = await fetch(`${bridgeBase}/state`, {
              method: 'POST',
              headers: { 'Content-Type': 'text/plain;charset=UTF-8' },
              body: JSON.stringify({ sessions, inputFocused: inputFocused() }),
            });
            if (!response.ok) throw new Error(`HTTP ${response.status}`);
          } catch (error) {
            if (bridgeBase) {
              try { if (source) source.close() } catch { /* ignore */ }
              source = null;
            }
            bridgeBase = null;
          }
        };

        const disposeSessions = ctx.sessions.list.subscribe(() => { publish(); });
        const disposeWorkspaces = ctx.workspaces.list.subscribe(() => { publish(); });
        const disposeStatus = ctx.uiSession.sessionStatus.subscribe(() => { publish(); });

        const onFocusChange = () => { publish(); };
        if (typeof document !== 'undefined') {
          document.addEventListener('focusin', onFocusChange, true);
          document.addEventListener('focusout', onFocusChange, true);
        }
        if (typeof window !== 'undefined') {
          window.addEventListener('focus', onFocusChange);
          window.addEventListener('blur', onFocusChange);
        }

        const heartbeat = setInterval(() => { publish(); }, 1200);
        const discovery = setInterval(() => { discover(); }, 2000);
        discover();

        return () => {
          disposed = true;
          clearInterval(heartbeat);
          clearInterval(discovery);
          disposeSessions();
          disposeWorkspaces();
          disposeStatus();
          if (typeof document !== 'undefined') {
            document.removeEventListener('focusin', onFocusChange, true);
            document.removeEventListener('focusout', onFocusChange, true);
          }
          if (typeof window !== 'undefined') {
            window.removeEventListener('focus', onFocusChange);
            window.removeEventListener('blur', onFocusChange);
          }
          if (source) {
            try { source.close() } catch { /* ignore */ }
            source = null;
          }
        };
      }, 'whale-office: session bridge');
    }

    return {
      inject,
      apply,
      __internals: {
        STRINGS: {},
        buildRankedSessions,
        classifySession,
        classifySubagent,
        inputFocused,
      },
    };
  },
});

/**
 * Host half of the whale-office bundle: hosts the localhost bridge used by the
 * Web half (live Session state in, "open Session" commands out) and launches
 * the always-on-top, borderless desktop-pet window outside the DSH window.
 * (v3.0.0 assets: seven offices - default plus Christmas / Lunar New Year /
 * Halloween / Mid-Autumn / Valentine / Sakura spring - 11 session-hashed hats
 * plus bare-headed, eight draggable props (water cooler, coffee machine and
 * six theme-bound holiday props) sharing ground-anchor Y depth with whales,
 * dynamic water/coffee stand points, off-duty whale personalities, full
 * sub-whale enter/done/exit lifecycle, seventh-session eviction priorities
 * and a +N queue badge,
 * a per-pixel-alpha layered window for smooth anti-aliased office edges,
 * hat styles that follow each whale frame's measured head bob/sway,
 * sub-agent baby whales with laptops, standalone empty
 * chairs, animated monitor overlays and the three-frame sliding glass door.
 * The sprite flips to face its walking direction, desks are hash-assigned, and
 * a returning whale takes another free desk when its favorite is occupied.)
 */
import http from 'node:http'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import crypto from 'node:crypto'
import { spawn } from 'node:child_process'
import { fileURLToPath } from 'node:url'

const HERE = path.dirname(fileURLToPath(import.meta.url))
const PET_DIR = path.join(HERE, 'pet')
const PET_SCRIPT = path.join(PET_DIR, 'desktop-pet-modular.ps1')
// Native Go runtime (Go + Win32 UpdateLayeredWindow, built by tools/build-pet.ps1
// or the release workflow). Preferred whenever present; the PowerShell/WPF
// script stays as a fallback for source checkouts without a built binary.
const PET_BIN = path.join(PET_DIR, 'dsh-whale-pet.exe')
const PORTS = Array.from({ length: 14 }, (_, index) => 39527 + index)
const KNOWN_STATES = new Set(['approval', 'question', 'waiting', 'running', 'done', 'failed', 'idle'])
const KNOWN_SUB_STATES = new Set(['typing', 'waiting_approval'])
const LOG_FILE = path.join(os.tmpdir(), 'dsh-whale-pet-host.log')
// This host process owns the data directory and performs the writes requested
// by the pet over the local bridge (the pet may run at low integrity when the
// workspace carries a Low mandatory label, where direct saves fail silently).
const DATA_DIR = path.join(process.env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local'), 'dsh-whale-pet')
const PERSIST_FILES = new Set(['position.json', 'workstations_v1.json', 'furniture_v2.json', 'theme.txt', 'dock.json'])
const MAX_BODY = 256 * 1024

function log(message) {
  try {
    fs.appendFileSync(LOG_FILE, `[${new Date().toISOString()}] ${message}\n`)
  } catch {
    /* logging is best-effort */
  }
}

// DSH marks the workspace with a Low mandatory-integrity label, and Windows
// starts executables living there at Low integrity too. A Low-integrity process
// cannot register a taskbar icon (Shell_NotifyIconW fails with
// ERROR_ACCESS_DENIED), so launch the native pet from a staged copy under
// %LOCALAPPDATA% (normal Medium integrity) with -AssetsDir still pointing at
// the plugin's pet directory.
const RUNTIME_DIR = path.join(DATA_DIR, 'runtime')
const STAGED_PET_BIN = path.join(RUNTIME_DIR, 'dsh-whale-pet.exe')

function stagePetBinary() {
  try {
    fs.mkdirSync(RUNTIME_DIR, { recursive: true })
    const src = fs.statSync(PET_BIN)
    let needsCopy = true
    try {
      const dst = fs.statSync(STAGED_PET_BIN)
      needsCopy = dst.size !== src.size || dst.mtimeMs !== src.mtimeMs
    } catch {
      /* not staged yet */
    }
    if (needsCopy) {
      const tmp = `${STAGED_PET_BIN}.${process.pid}.tmp`
      fs.copyFileSync(PET_BIN, tmp)
      fs.utimesSync(tmp, src.atime, src.mtime)
      fs.renameSync(tmp, STAGED_PET_BIN)
      log(`staged go pet binary -> ${STAGED_PET_BIN}`)
    }
    return STAGED_PET_BIN
  } catch (error) {
    log(`stage pet binary failed: ${error && error.message}`)
    return PET_BIN
  }
}

export function sanitizeSessions(input) {
  if (!Array.isArray(input)) return []
  const out = []
  for (let i = 0; i < input.length && out.length < 100; i++) {
    const item = input[i]
    if (!item || typeof item !== 'object') continue
    if (typeof item.id !== 'string' || item.id.length === 0 || item.id.length > 200) continue
    const state = KNOWN_STATES.has(item.state) ? item.state : 'idle'
    const title = typeof item.title === 'string' ? item.title.slice(0, 240) : ''
    const updatedAt = typeof item.updatedAt === 'number' && Number.isFinite(item.updatedAt) ? item.updatedAt : 0
    const entry = { id: item.id, title, state, updatedAt }
    if (Array.isArray(item.subagents)) {
      const subagents = []
      for (let j = 0; j < item.subagents.length && subagents.length < 4; j++) {
        const sub = item.subagents[j]
        if (!sub || typeof sub !== 'object') continue
        if (typeof sub.id !== 'string' || sub.id.length === 0 || sub.id.length > 200) continue
        if (!KNOWN_SUB_STATES.has(sub.state)) continue
        subagents.push({ id: sub.id, state: sub.state })
      }
      if (subagents.length) entry.subagents = subagents
    }
    out.push(entry)
  }
  return out
}

function readBody(request) {
  return new Promise((resolve, reject) => {
    let size = 0
    const chunks = []
    request.on('data', chunk => {
      size += chunk.length
      if (size > MAX_BODY) {
        reject(new Error('request body too large'))
        request.destroy()
        return
      }
      chunks.push(chunk)
    })
    request.on('end', () => resolve(Buffer.concat(chunks).toString('utf8')))
    request.on('error', reject)
  })
}

function corsHeaders(response) {
  response.setHeader('Access-Control-Allow-Origin', '*')
  response.setHeader('Access-Control-Allow-Methods', 'GET,POST,OPTIONS')
  response.setHeader('Access-Control-Allow-Headers', 'Content-Type')
  response.setHeader('Cache-Control', 'no-store')
}

function sendJson(response, status, value) {
  corsHeaders(response)
  response.statusCode = status
  response.setHeader('Content-Type', 'application/json; charset=utf-8')
  response.end(JSON.stringify(value))
}

export function apply(ctx) {
  ctx.effect(() => {
    let active = true
    let server = null
    let pet = null
    let port = 0
    let keepAlive = null
    let lastHostCheck = 0
    const clients = new Set()
    const instanceId = crypto.randomUUID()
    const stateFile = path.join(os.tmpdir(), `dsh-whale-pet-${process.pid}-${instanceId.slice(0, 8)}.json`)
    let latest = { sessions: [], inputFocused: false, updatedAt: Date.now() }

    const writeStateFile = () => {
      if (!active) return
      const payload = JSON.stringify({
        instanceId,
        hostPid: process.pid,
        bridgePort: port,
        ...latest,
      })
      try {
        if (process.platform === 'win32') {
          // The pet PowerShell process reads this file with FileShare.ReadWrite
          // (no Delete sharing), so rename-over-existing fails with EPERM on
          // Windows and spammed the host log every state update. Write in place.
          fs.writeFileSync(stateFile, payload, 'utf8')
        } else {
          const temp = `${stateFile}.tmp`
          fs.writeFileSync(temp, payload, 'utf8')
          fs.renameSync(temp, stateFile)
        }
      } catch (error) {
        log(`writeStateFile failed: ${error && error.message}`)
      }
    }

    const broadcastOpen = id => {
      const frame = `event: whale-open\ndata: ${JSON.stringify({ id })}\n\n`
      for (const response of clients) {
        try { response.write(frame) } catch { clients.delete(response) }
      }
      return clients.size
    }

    const handle = async (request, response) => {
      const method = request.method || 'GET'
      if (method === 'OPTIONS') {
        corsHeaders(response)
        response.statusCode = 204
        response.end()
        return
      }
      const url = new URL(request.url || '/', 'http://127.0.0.1')
      if (url.pathname === '/health' && method === 'GET') {
        sendJson(response, 200, {
          service: 'dsh-whale-pet',
          instanceId,
          port,
          clients: clients.size,
          petRunning: pet !== null && pet.exitCode === null,
        })
        return
      }
      if (url.pathname === '/state' && method === 'GET') {
        sendJson(response, 200, latest)
        return
      }
      if (url.pathname === '/state' && method === 'POST') {
        try {
          const body = JSON.parse(await readBody(request) || '{}')
          latest = {
            sessions: sanitizeSessions(body.sessions),
            inputFocused: body.inputFocused === true,
            updatedAt: Date.now(),
          }
          writeStateFile()
          sendJson(response, 200, { ok: true, sessions: latest.sessions.length })
        } catch (error) {
          sendJson(response, 400, { ok: false, error: String(error && error.message || error) })
        }
        return
      }
      if (url.pathname === '/open') {
        let id = url.searchParams.get('id') || ''
        if (!id && method === 'POST') {
          try {
            const body = JSON.parse(await readBody(request) || '{}')
            if (typeof body.id === 'string') id = body.id
          } catch { /* reported below */ }
        }
        if (!id) {
          sendJson(response, 400, { ok: false, error: 'id is required' })
          return
        }
        const delivered = broadcastOpen(id)
        log(`open requested id=${id} delivered=${delivered}`)
        sendJson(response, 200, { ok: true, id, delivered })
        return
      }
      if (url.pathname === '/events' && method === 'GET') {
        corsHeaders(response)
        response.statusCode = 200
        response.setHeader('Content-Type', 'text/event-stream; charset=utf-8')
        response.setHeader('Connection', 'keep-alive')
        response.setHeader('X-Accel-Buffering', 'no')
        if (typeof response.flushHeaders === 'function') response.flushHeaders()
        response.write('retry: 1500\n\n')
        clients.add(response)
        request.on('close', () => clients.delete(response))
        return
      }
      if (url.pathname === '/persist' && method === 'POST') {
        const name = url.searchParams.get('name') || ''
        if (!PERSIST_FILES.has(name)) {
          sendJson(response, 400, { ok: false, error: 'unsupported data file' })
          return
        }
        try {
          const body = await readBody(request)
          fs.mkdirSync(DATA_DIR, { recursive: true })
          const target = path.join(DATA_DIR, name)
          const tmp = path.join(DATA_DIR, `.tmp-${process.pid}-${Date.now()}`)
          fs.writeFileSync(tmp, body, 'utf8')
          try {
            fs.renameSync(tmp, target)
          } catch {
            try { fs.unlinkSync(tmp) } catch { /* ignore */ }
            fs.writeFileSync(target, body, 'utf8')
          }
          sendJson(response, 200, { ok: true })
        } catch (error) {
          log(`persist ${name} failed: ${error && error.message}`)
          sendJson(response, 500, { ok: false, error: String(error && error.message || error) })
        }
        return
      }
      if (url.pathname === '/forget' && method === 'POST') {
        const name = url.searchParams.get('name') || ''
        if (!PERSIST_FILES.has(name)) {
          sendJson(response, 400, { ok: false, error: 'unsupported data file' })
          return
        }
        try {
          fs.rmSync(path.join(DATA_DIR, name), { force: true })
          sendJson(response, 200, { ok: true })
        } catch (error) {
          sendJson(response, 500, { ok: false, error: String(error && error.message || error) })
        }
        return
      }
      if (url.pathname === '/petlog' && method === 'POST') {
        try {
          const text = await readBody(request)
          fs.appendFileSync(LOG_FILE, text)
          sendJson(response, 200, { ok: true })
        } catch {
          sendJson(response, 500, { ok: false })
        }
        return
      }
      sendJson(response, 404, { ok: false, error: 'not found' })
    }

    const listenOn = candidate => new Promise((resolve, reject) => {
      const next = http.createServer((request, response) => {
        handle(request, response).catch(error => {
          log(`request failed: ${error && error.stack || error}`)
          try { sendJson(response, 500, { ok: false, error: 'internal error' }) } catch { /* closed */ }
        })
      })
      next.once('error', error => {
        try { next.close() } catch { /* ignore */ }
        reject(error)
      })
      next.listen(candidate, '127.0.0.1', () => {
        next.removeAllListeners('error')
        next.on('error', error => log(`server error: ${error && error.message}`))
        resolve(next)
      })
    })

    const spawnPet = () => {
      if (!active || pet !== null) return
      const commonArgs = [
        '-StateFile', stateFile,
        '-BridgeUrl', `http://127.0.0.1:${port}`,
        '-InstanceId', instanceId,
        '-HostPid', String(process.pid),
        '-AssetsDir', PET_DIR,
        '-LogFile', LOG_FILE,
      ]
      const useGo = fs.existsSync(PET_BIN)
      if (!useGo && !fs.existsSync(PET_SCRIPT)) {
        log(`pet runtime missing: ${PET_BIN} / ${PET_SCRIPT}`)
        return
      }
      try {
        const petBin = useGo ? stagePetBinary() : PET_BIN
        const child = useGo
          ? spawn(petBin, commonArgs, { windowsHide: true, stdio: ['ignore', 'ignore', 'ignore'] })
          : spawn('powershell.exe', [
            '-NoLogo', '-NoProfile', '-STA', '-ExecutionPolicy', 'Bypass', '-WindowStyle', 'Hidden',
            '-File', PET_SCRIPT, ...commonArgs,
          ], { windowsHide: true, stdio: ['ignore', 'ignore', 'ignore'] })
        pet = child
        log(useGo ? `spawned go pet pid=${child.pid} bin=${petBin}` : `spawned pet pid=${child.pid} script=${PET_SCRIPT}`)
        child.on('error', error => { log(`pet spawn error: ${error && error.message}`) })
        child.on('exit', (code, signal) => {
          log(`pet exited pid=${child.pid} code=${code} signal=${signal}`)
          if (pet === child) pet = null
        })
      } catch (error) {
        log(`failed to spawn pet: ${error && error.stack || error}`)
      }
    }

    writeStateFile()

    ;(async () => {
      let lastError = null
      for (const candidate of PORTS) {
        if (!active) return
        try {
          server = await listenOn(candidate)
          port = candidate
          break
        } catch (error) {
          lastError = error
          log(`port ${candidate} unavailable: ${error && error.code}`)
        }
      }
      if (!active) return
      if (!server) {
        log(`could not bind a bridge port: ${lastError && lastError.message}`)
        return
      }
      log(`bridge listening on 127.0.0.1:${port} instance=${instanceId}`)
      writeStateFile()
      spawnPet()
      keepAlive = setInterval(() => {
        if (!active) return
        for (const response of clients) {
          try { response.write(': keepalive\n\n') } catch { clients.delete(response) }
        }
        const now = Date.now()
        if (now - lastHostCheck > 1000) {
          lastHostCheck = now
          if (pet === null) {
            // Keep the bridge alive for state publishing even if the pet was closed;
            // the user can reload the plugin to bring the desktop pet back.
          }
        }
      }, 15000)
      if (keepAlive && typeof keepAlive.unref === 'function') keepAlive.unref()
    })().catch(error => log(`startup failed: ${error && error.stack || error}`))

    return () => {
      active = false
      if (keepAlive) clearInterval(keepAlive)
      for (const response of clients) {
        try { response.end() } catch { /* ignore */ }
      }
      clients.clear()
      if (server) {
        try { server.close() } catch { /* ignore */ }
      }
      if (pet && pet.exitCode === null) {
        try { pet.kill() } catch { /* ignore */ }
      }
      try { fs.unlinkSync(stateFile) } catch { /* ignore */ }
      log(`disposed instance=${instanceId}`)
    }
  }, 'whale-office: desktop pet bridge')
}

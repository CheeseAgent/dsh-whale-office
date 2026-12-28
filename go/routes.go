package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
)

// IdleNetwork mirrors pet/idle_routes.json: a floor-only node graph baked for
// the default office layout. Dynamic layouts re-route through RouteNav using
// these polylines as the safe corridor skeleton.
type IdleNetwork struct {
	Nodes     map[string]Point
	NodeOrder []string
	Routes    map[string]map[string][]Point
	LoopKeys  []string
	NapKeys   []string
	WaterKey  string
	DoorKey   string
}

func loadIdleNetwork(assetsDir string) (*IdleNetwork, error) {
	raw, err := os.ReadFile(filepath.Join(assetsDir, "idle_routes.json"))
	if err != nil {
		return nil, err
	}
	// tolerate UTF-8 BOM
	if len(raw) >= 3 && raw[0] == 0xEF && raw[1] == 0xBB && raw[2] == 0xBF {
		raw = raw[3:]
	}
	var doc struct {
		Nodes     map[string][]float64             `json:"nodes"`
		Routes    map[string]map[string][][]float64 `json:"routes"`
		LoopKeys  []string                         `json:"loopKeys"`
		NapKeys   []string                         `json:"napKeys"`
		WaterKey  string                           `json:"waterKey"`
		DoorKey   string                           `json:"doorKey"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	net := &IdleNetwork{
		Nodes:    make(map[string]Point, len(doc.Nodes)),
		Routes:   make(map[string]map[string][]Point, len(doc.Routes)),
		LoopKeys: doc.LoopKeys,
		NapKeys:  doc.NapKeys,
		WaterKey: doc.WaterKey,
		DoorKey:  doc.DoorKey,
	}
	for k, v := range doc.Nodes {
		if len(v) >= 2 {
			net.Nodes[k] = Point{X: v[0], Y: v[1]}
		}
	}
	net.NodeOrder = make([]string, 0, len(net.Nodes))
	for k := range net.Nodes {
		net.NodeOrder = append(net.NodeOrder, k)
	}
	sort.Strings(net.NodeOrder)
	for from, dests := range doc.Routes {
		m := make(map[string][]Point, len(dests))
		for to, pts := range dests {
			poly := make([]Point, 0, len(pts))
			for _, p := range pts {
				if len(p) >= 2 {
					poly = append(poly, Point{X: p[0], Y: p[1]})
				}
			}
			m[to] = poly
		}
		net.Routes[from] = m
	}
	return net, nil
}

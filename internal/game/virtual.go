package game

import (
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/sirupsen/logrus"
	"gopkg.in/yaml.v3"
)

// --- Shared YAML specs ---

type VirtualItemSpec struct {
	Keywords    []string `yaml:"keywords"`
	Description string   `yaml:"description"`
}

type VirtualEncounterSpec struct {
	NPC    string `yaml:"npc"`
	EveryN int    `yaml:"every_n"`
	Offset int    `yaml:"offset"`
}

// --- 1D Virtual Route (trails, highways, rivers) ---

type RouteSegmentSpec struct {
	Name        string                 `yaml:"name"`
	WindowView  string                 `yaml:"window_view"`
	Prefix      string                 `yaml:"prefix"`
	Count       int                    `yaml:"count"`
	Dirs        []string               `yaml:"dirs"`
	Shorts      []string               `yaml:"shorts"`
	Openings    []string               `yaml:"openings"`
	Details     []string               `yaml:"details"`
	Atmospheres []string               `yaml:"atmospheres"`
	Items       []VirtualItemSpec      `yaml:"items"`
	Encounters  []VirtualEncounterSpec `yaml:"encounters"`
}

type RouteSpec struct {
	ID              string             `yaml:"id"`
	Seed            int64              `yaml:"seed"`
	KmPerRoom       int                `yaml:"km_per_room"`
	ForwardDir      string             `yaml:"forward_dir"`
	BackwardDir     string             `yaml:"backward_dir"`
	StartRoom       string             `yaml:"start_room"`
	StartLabel      string             `yaml:"start_label"`
	EndRoom         string             `yaml:"end_room"`
	EndLabel        string             `yaml:"end_label"`
	MilestoneNote   string             `yaml:"milestone_note"`
	MilestoneDesc   string             `yaml:"milestone_desc"`
	MilestoneHeader string             `yaml:"milestone_header"`
	LandmarksByKm   map[int]string     `yaml:"landmarks_by_km"`
	Segments        []RouteSegmentSpec `yaml:"segments"`
}

type routeStep struct {
	GlobalIdx  int
	LocalIdx   int
	Km         int
	Path       string
	SegmentIdx int
	IsLandmark bool
}

type VirtualRoute struct {
	Spec      RouteSpec
	Steps     []routeStep
	PathToIdx map[string]int
	TotalKm   int
}

func deterministicPick(seed int64, salt uint64, items []string) string {
	if len(items) == 0 {
		return ""
	}
	h := fnv.New64a()
	_, _ = fmt.Fprintf(h, "%d:%d", seed, salt)
	idx := h.Sum64() % uint64(len(items))
	return items[idx]
}

func compileRouteSpec(spec RouteSpec) (*VirtualRoute, error) {
	if spec.ID == "" {
		return nil, fmt.Errorf("route spec missing id")
	}
	if spec.KmPerRoom <= 0 {
		spec.KmPerRoom = 5
	}
	if spec.ForwardDir == "" {
		spec.ForwardDir = "wschod"
	}
	if spec.BackwardDir == "" {
		spec.BackwardDir = "zachod"
	}

	vr := &VirtualRoute{
		Spec:      spec,
		PathToIdx: make(map[string]int),
	}

	globalIdx := 0
	for segIdx, seg := range spec.Segments {
		if seg.Count <= 0 {
			continue
		}
		for localIdx := 0; localIdx < seg.Count; localIdx++ {
			km := (globalIdx + 1) * spec.KmPerRoom
			path := fmt.Sprintf("%s%03d", seg.Prefix, km)
			isLandmark := false
			if lm, ok := spec.LandmarksByKm[km]; ok && lm != "" {
				path = strings.TrimSuffix(strings.Trim(lm, "/"), ".gms")
				isLandmark = true
			}
			vr.Steps = append(vr.Steps, routeStep{
				GlobalIdx:  globalIdx,
				LocalIdx:   localIdx,
				Km:         km,
				Path:       path,
				SegmentIdx: segIdx,
				IsLandmark: isLandmark,
			})
			vr.PathToIdx[path] = globalIdx
			globalIdx++
		}
	}
	if len(vr.Steps) == 0 {
		return nil, fmt.Errorf("route %q produced 0 rooms", spec.ID)
	}
	vr.TotalKm = len(vr.Steps) * spec.KmPerRoom
	return vr, nil
}

func (vr *VirtualRoute) neighbors(idx int) (prevPath, nextPath string) {
	if idx == 0 {
		prevPath = vr.Spec.StartRoom
	} else {
		prevPath = vr.Steps[idx-1].Path
	}
	if idx == len(vr.Steps)-1 {
		nextPath = vr.Spec.EndRoom
	} else {
		nextPath = vr.Steps[idx+1].Path
	}
	return prevPath, nextPath
}

func (vr *VirtualRoute) stepForwardDir(idx int) string {
	if idx < 0 || idx >= len(vr.Steps) {
		return vr.Spec.ForwardDir
	}
	step := vr.Steps[idx]
	seg := vr.Spec.Segments[step.SegmentIdx]
	if len(seg.Dirs) > 0 {
		raw := seg.Dirs[step.LocalIdx%len(seg.Dirs)]
		if info, ok := LookupDirection(raw); ok {
			return info.Canonical
		}
		if raw != "" {
			return raw
		}
	}
	return vr.Spec.ForwardDir
}

func (vr *VirtualRoute) stepBackwardDir(idx int) string {
	if idx <= 0 {
		return vr.Spec.BackwardDir
	}
	prevFwd := vr.stepForwardDir(idx - 1)
	if opp := OppositeDirection(prevFwd); opp != "" {
		return opp
	}
	return vr.Spec.BackwardDir
}

func (vr *VirtualRoute) ensureExitsAndMeta(r *Room, idx int) {
	step := vr.Steps[idx]
	seg := vr.Spec.Segments[step.SegmentIdx]
	r.Props["virtual_route"] = vr.Spec.ID
	r.Props["virtual_biome"] = seg.Name
	r.Props["virtual_km"] = step.Km
	r.Props["km_per_room"] = vr.Spec.KmPerRoom
	if step.IsLandmark {
		r.Props["virtual_landmark"] = true
	}

	backDir := vr.stepBackwardDir(idx)
	fwdDir := vr.stepForwardDir(idx)

	prevPath, nextPath := vr.neighbors(idx)
	if prevPath != "" {
		if _, exists := r.FindExit(backDir); !exists {
			ex := Exit{Direction: backDir, Display: backDir, TargetRoom: prevPath}
			if info, ok := LookupDirection(backDir); ok {
				ex.Direction = info.Canonical
				ex.Display = info.Display
				ex.Aliases = info.Aliases
			}
			r.Exits = append(r.Exits, ex)
		}
	}
	if nextPath != "" {
		if _, exists := r.FindExit(fwdDir); !exists {
			ex := Exit{Direction: fwdDir, Display: fwdDir, TargetRoom: nextPath}
			if info, ok := LookupDirection(fwdDir); ok {
				ex.Direction = info.Canonical
				ex.Display = info.Display
				ex.Aliases = info.Aliases
			}
			r.Exits = append(r.Exits, ex)
		}
	}
}

func (vr *VirtualRoute) MaterializeRoom(w *World, idx int) *Room {
	step := vr.Steps[idx]
	seg := vr.Spec.Segments[step.SegmentIdx]

	r := NewRoom(step.Path, nil)
	r.BaseLight = 1

	shortBase := deterministicPick(vr.Spec.Seed, uint64(idx)*31+1, seg.Shorts)
	if shortBase == "" {
		shortBase = seg.Name
	}
	r.Short = shortBase

	parts := make([]string, 0, 4)
	if op := deterministicPick(vr.Spec.Seed, uint64(idx)*31+7, seg.Openings); op != "" {
		parts = append(parts, op)
	}
	if det := deterministicPick(vr.Spec.Seed, uint64(idx)*31+13, seg.Details); det != "" {
		parts = append(parts, det)
	}
	if atm := deterministicPick(vr.Spec.Seed, uint64(idx)*31+19, seg.Atmospheres); atm != "" {
		parts = append(parts, atm)
	}
	kmToEnd := vr.TotalKm - step.Km
	if kmToEnd < 0 {
		kmToEnd = 0
	}
	milestoneNote := vr.Spec.MilestoneNote
	if milestoneNote == "" {
		milestoneNote = "Przy trakcie stoi kamień milowy."
	}
	milestoneDesc := vr.Spec.MilestoneDesc
	if milestoneDesc == "" {
		milestoneDesc = "Kamień milowy z wybitym kilometrażem trasy. Możesz go przeczytać."
	}
	milestoneHeader := vr.Spec.MilestoneHeader
	if milestoneHeader == "" {
		milestoneHeader = "KAMIEŃ MILOWY"
	}
	parts = append(parts, milestoneNote)
	r.Long = strings.Join(parts, " ")

	for _, it := range seg.Items {
		r.RoomItems = append(r.RoomItems, RoomItem{
			Keywords:    it.Keywords,
			Description: it.Description,
		})
	}
	r.RoomItems = append(r.RoomItems, RoomItem{
		Keywords:    []string{"kamien", "slupek", "kilometraz", "znak", "tabliczke"},
		Description: milestoneDesc,
	})
	r.CmdItems = append(r.CmdItems, CmdItem{
		Keywords: []string{"kamien", "slupek", "kilometraz", "znak", "tabliczke", "napis"},
		Verbs:    []string{"przeczytaj", "czytaj"},
		Static: fmt.Sprintf("\n  === %s (KM %d / %d) ===\n  Odcinek : %s\n  Do %s : %d km\n  Do %s : %d km\n",
			milestoneHeader, step.Km, vr.TotalKm, seg.Name, vr.Spec.StartLabel, step.Km, vr.Spec.EndLabel, kmToEnd),
	})

	vr.ensureExitsAndMeta(r, idx)
	vr.spawnEncounters(w, r, idx)
	return r
}

func (vr *VirtualRoute) spawnEncounters(w *World, r *Room, idx int) {
	step := vr.Steps[idx]
	seg := vr.Spec.Segments[step.SegmentIdx]
	for _, enc := range seg.Encounters {
		if enc.NPC == "" || enc.EveryN <= 0 {
			continue
		}
		if (step.LocalIdx+enc.Offset)%enc.EveryN == 0 {
			// Avoid duplicate live NPCs of same script on reset
			already := false
			for _, n := range r.NPCs {
				if n.Alive && n.ScriptPath == strings.TrimSuffix(enc.NPC, ".gms") {
					already = true
					break
				}
			}
			if !already {
				if _, err := w.SpawnNPC(enc.NPC, r); err != nil {
					logrus.Errorf("VirtualRoute %q encounter spawn %q failed: %v", vr.Spec.ID, enc.NPC, err)
				}
			}
		}
	}
}

// --- 2D Virtual Grid (deserts, forests, swamps, plains) ---

type GridBiomeSpec struct {
	Name        string                 `yaml:"name"`
	Shorts      []string               `yaml:"shorts"`
	Openings    []string               `yaml:"openings"`
	Details     []string               `yaml:"details"`
	Atmospheres []string               `yaml:"atmospheres"`
	Items       []VirtualItemSpec      `yaml:"items"`
	Encounters  []VirtualEncounterSpec `yaml:"encounters"`
}

type GridZoneSpec struct {
	X1    int           `yaml:"x1"`
	Y1    int           `yaml:"y1"`
	X2    int           `yaml:"x2"`
	Y2    int           `yaml:"y2"`
	Biome GridBiomeSpec `yaml:"biome"`
}

type GridPortalSpec struct {
	X      int    `yaml:"x"`
	Y      int    `yaml:"y"`
	Dir    string `yaml:"dir"`
	Target string `yaml:"target"`
}

type GridSpec struct {
	ID           string           `yaml:"id"`
	Prefix       string           `yaml:"prefix"`
	Width        int              `yaml:"width"`
	Height       int              `yaml:"height"`
	Seed         int64            `yaml:"seed"`
	DefaultBiome GridBiomeSpec    `yaml:"default_biome"`
	Zones        []GridZoneSpec   `yaml:"zones"`
	Portals      []GridPortalSpec `yaml:"portals"`
}

type VirtualGrid struct {
	Spec GridSpec
}

func (vg *VirtualGrid) CellPath(x, y int) string {
	return fmt.Sprintf("%s%02d_%02d", vg.Spec.Prefix, x, y)
}

func (vg *VirtualGrid) ParsePath(path string) (int, int, bool) {
	if !strings.HasPrefix(path, vg.Spec.Prefix) {
		return 0, 0, false
	}
	suffix := strings.TrimPrefix(path, vg.Spec.Prefix)
	parts := strings.Split(suffix, "_")
	if len(parts) != 2 {
		return 0, 0, false
	}
	x, err1 := strconv.Atoi(parts[0])
	y, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return 0, 0, false
	}
	if x < 0 || x >= vg.Spec.Width || y < 0 || y >= vg.Spec.Height {
		return 0, 0, false
	}
	if vg.CellPath(x, y) != path {
		return 0, 0, false
	}
	return x, y, true
}

func (vg *VirtualGrid) biomeAt(x, y int) GridBiomeSpec {
	b := vg.Spec.DefaultBiome
	for _, z := range vg.Spec.Zones {
		if x >= z.X1 && x <= z.X2 && y >= z.Y1 && y <= z.Y2 {
			b = z.Biome
		}
	}
	return b
}

func (vg *VirtualGrid) ensureExitsAndMeta(r *Room, x, y int) {
	biome := vg.biomeAt(x, y)
	r.Props["virtual_grid"] = vg.Spec.ID
	r.Props["virtual_biome"] = biome.Name
	r.Props["virtual_x"] = x
	r.Props["virtual_y"] = y

	addIfMissing := func(dir, target string) {
		if _, exists := r.FindExit(dir); exists {
			return
		}
		ex := Exit{Direction: dir, Display: dir, TargetRoom: target}
		if info, ok := LookupDirection(dir); ok {
			ex.Direction = info.Canonical
			ex.Display = info.Display
			ex.Aliases = info.Aliases
		}
		r.Exits = append(r.Exits, ex)
	}

	// Portals take precedence over default grid neighbor exits in the same direction.
	for _, p := range vg.Spec.Portals {
		if p.X == x && p.Y == y {
			addIfMissing(p.Dir, strings.TrimSuffix(p.Target, ".gms"))
		}
	}
	if y > 0 {
		addIfMissing("polnoc", vg.CellPath(x, y-1))
	}
	if y < vg.Spec.Height-1 {
		addIfMissing("poludnie", vg.CellPath(x, y+1))
	}
	if x < vg.Spec.Width-1 {
		addIfMissing("wschod", vg.CellPath(x+1, y))
	}
	if x > 0 {
		addIfMissing("zachod", vg.CellPath(x-1, y))
	}
}

func (vg *VirtualGrid) spawnEncounters(w *World, r *Room, x, y int) {
	biome := vg.biomeAt(x, y)
	salt := uint64(y*vg.Spec.Width + x)
	for _, enc := range biome.Encounters {
		if enc.NPC == "" || enc.EveryN <= 0 {
			continue
		}
		if (int(salt)+enc.Offset)%enc.EveryN == 0 {
			already := false
			targetScript := strings.TrimSuffix(enc.NPC, ".gms")
			for _, n := range r.NPCs {
				if n.Alive && n.ScriptPath == targetScript {
					already = true
					break
				}
			}
			if !already {
				if _, err := w.SpawnNPC(enc.NPC, r); err != nil {
					logrus.Errorf("VirtualGrid %q encounter spawn %q failed: %v", vg.Spec.ID, enc.NPC, err)
				}
			}
		}
	}
}

func (vg *VirtualGrid) MaterializeRoom(w *World, x, y int) *Room {
	path := vg.CellPath(x, y)
	biome := vg.biomeAt(x, y)
	salt := uint64(y*vg.Spec.Width + x)

	r := NewRoom(path, nil)
	r.BaseLight = 1

	shortBase := deterministicPick(vg.Spec.Seed, salt*37+1, biome.Shorts)
	if shortBase == "" {
		shortBase = biome.Name
	}
	r.Short = shortBase

	parts := make([]string, 0, 3)
	if op := deterministicPick(vg.Spec.Seed, salt*37+5, biome.Openings); op != "" {
		parts = append(parts, op)
	}
	if det := deterministicPick(vg.Spec.Seed, salt*37+11, biome.Details); det != "" {
		parts = append(parts, det)
	}
	if atm := deterministicPick(vg.Spec.Seed, salt*37+17, biome.Atmospheres); atm != "" {
		parts = append(parts, atm)
	}
	r.Long = strings.Join(parts, " ")

	for _, it := range biome.Items {
		r.RoomItems = append(r.RoomItems, RoomItem{Keywords: it.Keywords, Description: it.Description})
	}

	vg.ensureExitsAndMeta(r, x, y)
	vg.spawnEncounters(w, r, x, y)
	return r
}

// --- World integration ---

func (w *World) LoadRoute(relPath string) (*VirtualRoute, error) {
	fullPath := filepath.Join(w.MudlibPath, relPath)
	b, err := os.ReadFile(fullPath)
	if err != nil {
		return nil, fmt.Errorf("error reading route YAML %q: %w", relPath, err)
	}
	var spec RouteSpec
	if err := yaml.Unmarshal(b, &spec); err != nil {
		return nil, fmt.Errorf("error parsing route YAML %q: %w", relPath, err)
	}
	vr, err := compileRouteSpec(spec)
	if err != nil {
		return nil, err
	}
	w.Routes[vr.Spec.ID] = vr
	return vr, nil
}

func (w *World) LoadGrid(relPath string) (*VirtualGrid, error) {
	fullPath := filepath.Join(w.MudlibPath, relPath)
	b, err := os.ReadFile(fullPath)
	if err != nil {
		return nil, fmt.Errorf("error reading grid YAML %q: %w", relPath, err)
	}
	var spec GridSpec
	if err := yaml.Unmarshal(b, &spec); err != nil {
		return nil, fmt.Errorf("error parsing grid YAML %q: %w", relPath, err)
	}
	if spec.ID == "" || spec.Width <= 0 || spec.Height <= 0 {
		return nil, fmt.Errorf("grid %q requires id, width>0, height>0", relPath)
	}
	vg := &VirtualGrid{Spec: spec}
	w.Grids[spec.ID] = vg
	return vg, nil
}

func (w *World) materializeVirtualRoom(path string) (*Room, bool) {
	routeIDs := make([]string, 0, len(w.Routes))
	for id := range w.Routes {
		routeIDs = append(routeIDs, id)
	}
	sort.Strings(routeIDs)
	for _, id := range routeIDs {
		vr := w.Routes[id]
		if idx, ok := vr.PathToIdx[path]; ok {
			return vr.MaterializeRoom(w, idx), true
		}
	}
	gridIDs := make([]string, 0, len(w.Grids))
	for id := range w.Grids {
		gridIDs = append(gridIDs, id)
	}
	sort.Strings(gridIDs)
	for _, id := range gridIDs {
		vg := w.Grids[id]
		if x, y, ok := vg.ParsePath(path); ok {
			return vg.MaterializeRoom(w, x, y), true
		}
	}
	return nil, false
}

// attachVirtualRouteMeta ensures hand-crafted .gms landmark/override rooms on any VirtualRoute
// or VirtualGrid receive metadata and all missing route/grid exits deterministically.
func (w *World) attachVirtualRouteMeta(path string, r *Room) {
	routeIDs := make([]string, 0, len(w.Routes))
	for id := range w.Routes {
		routeIDs = append(routeIDs, id)
	}
	sort.Strings(routeIDs)
	for _, id := range routeIDs {
		vr := w.Routes[id]
		if idx, ok := vr.PathToIdx[path]; ok {
			vr.ensureExitsAndMeta(r, idx)
		}
	}
	gridIDs := make([]string, 0, len(w.Grids))
	for id := range w.Grids {
		gridIDs = append(gridIDs, id)
	}
	sort.Strings(gridIDs)
	for _, id := range gridIDs {
		vg := w.Grids[id]
		if x, y, ok := vg.ParsePath(path); ok {
			vg.ensureExitsAndMeta(r, x, y)
		}
	}
}

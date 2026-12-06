package multipath

import (
	"fmt"
	"zhanghefan123/security_topology/modules/entities/real_entities/atlas/entities"
	"zhanghefan123/security_topology/modules/entities/real_entities/atlas/generate"
)

func compileAtlas(p *Plan, nodes map[string]Node) (err error) {
	// 旧分段器假定输入合法；边界把异常转换成规划失败，不允许下发部分结果。
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("Atlas segment compilation failed: %v", r)
		}
	}()
	paths := []*entities.Path{}
	shared := map[string]*entities.Node{}
	wanted := map[string]bool{}
	for i, route := range p.Paths {
		path := &entities.Path{PathId: i + 1}
		ids := []int{}
		for _, name := range route {
			if shared[name] == nil {
				shared[name] = &entities.Node{NodeName: name, Index: nodes[name].ID}
			}
			path.NodeList = append(path.NodeList, shared[name])
			ids = append(ids, nodes[name].ID)
		}
		paths = append(paths, path)
		wanted[pathKey(ids)] = true
	}
	var segments []*entities.Segment
	generate.HierarchyDivision(paths, 0, &segments)
	if len(segments) == 0 || len(segments) > 255 {
		return fmt.Errorf("Atlas segment count must be 1..255")
	}
	stack := []int{}
	rows := [][]int{}
	p.HeaderBytes = 62
	for i, s := range segments {
		if s.Depth < 0 || s.Depth > len(stack) || len(s.Path) < 2 {
			return fmt.Errorf("invalid Atlas hierarchy at segment %d", i+1)
		}
		parent := i + 1
		if s.Depth > 0 {
			parent = stack[s.Depth-1]
		} else if i != 0 {
			return fmt.Errorf("Atlas requires one root segment")
		}
		stack = append(stack[:s.Depth], i+1)
		row := []int{i + 1, nodes[p.Target].ID, s.Depth, parent, len(s.Path)}
		for _, n := range s.Path {
			row = append(row, n.Index)
		}
		rows = append(rows, row)
		p.HeaderBytes += 6 + 17*len(s.Path)
	}
	// 展开 segment 树，要求既不遗漏也不引入额外完整路径。
	expanded, err := expandSegment(rows, 0, nodes, len(p.Paths))
	if err != nil {
		return err
	}
	got := map[string]bool{}
	for _, ids := range expanded {
		key := pathKey(ids)
		if !wanted[key] {
			return fmt.Errorf("Atlas hierarchy introduces an unplanned path %s", key)
		}
		got[key] = true
	}
	if len(got) != len(wanted) {
		return fmt.Errorf("Atlas hierarchy does not cover the selected paths")
	}
	p.Nodes[p.Source].Multipath["source_segments"] = rows
	for name, n := range nodes {
		if name == p.Source {
			continue
		}
		for _, row := range rows {
			for _, id := range row[5:] {
				if id == n.ID {
					p.Nodes[name].Multipath["intermediate_segments"] = append(p.Nodes[name].Multipath["intermediate_segments"], row)
					break
				}
			}
		}
	}
	return nil
}

func expandSegment(rows [][]int, index int, nodes map[string]Node, limit int) ([][]int, error) {
	row := rows[index]
	path := row[5:]
	result := [][]int{{path[0]}}
	children := []int{}
	for i, r := range rows {
		if i != index && r[3] == row[0] {
			if r[2] != row[2]+1 || i <= index {
				return nil, fmt.Errorf("invalid Atlas parent")
			}
			children = append(children, i)
		}
	}
	used := map[int]bool{}
	for i := 1; i < len(path); i++ {
		options := [][]int{}
		for _, child := range children {
			c := rows[child][5:]
			if c[0] == path[i-1] && c[len(c)-1] == path[i] {
				used[child] = true
				sub, err := expandSegment(rows, child, nodes, limit)
				if err != nil {
					return nil, err
				}
				options = append(options, sub...)
			}
		}
		if len(options) == 0 {
			linked := false
			for _, n := range nodes {
				if n.ID == path[i-1] && outgoing(n, path[i]) != 0 {
					linked = true
					break
				}
			}
			if !linked {
				return nil, fmt.Errorf("Atlas segment has no real edge or child for %d -> %d", path[i-1], path[i])
			}
			options = [][]int{{path[i-1], path[i]}}
		}
		next := [][]int{}
		for _, prefix := range result {
			for _, suffix := range options {
				if len(next) >= limit {
					return nil, fmt.Errorf("Atlas expansion exceeds selected path count")
				}
				next = append(next, append(append([]int(nil), prefix...), suffix[1:]...))
			}
		}
		result = next
	}
	if len(used) != len(children) {
		return nil, fmt.Errorf("Atlas child does not match a parent edge")
	}
	return result, nil
}

package sort

import (
	"fmt"
	"sort"
	"strings"

	"rimgo/internal/rimworld"
)

// SortResult 是自动排序的结果。
type SortResult struct {
	Order        []string         `json:"order"`      // 新顺序（规范化小写 ID）
	Unresolved   []UnresolvedEdge `json:"unresolved"` // 破环时被放弃的边
	Cycles       []CycleInfo      `json:"cycles"`     // 完整的环路径与肇事规则
	AppliedTiers Tiers            `json:"tiers"`
}

// UnresolvedEdge 是被放弃的约束边。
type UnresolvedEdge struct {
	From    string     `json:"from"`
	To      string     `json:"to"`
	Weight  int64      `json:"weight"`
	Kind    string     `json:"kind"`
	Source  SourceKind `json:"source"`
	Force   bool       `json:"force"`
	Comment string     `json:"comment,omitempty"`
}

// CycleInfo 记录一次破环的完整环路径。
type CycleInfo struct {
	Path   []string         `json:"path"`
	Rules  []UnresolvedEdge `json:"rules"`
	Chosen UnresolvedEdge   `json:"chosen"`
}

// Sort 按文档算法生成推荐顺序：
// 1) 分层；2) 每层内用带优先级的 Kahn 拓扑排序，入度为 0 的候选中取在用户当前顺序里最靠前的；
// 3) 出现环时按权重反复删最弱边，权重相同按包名稳定，并记录完整环路径。
func Sort(activeIDs []string, mods []*rimworld.Mod, community, user *RulesFile, settings RuleSettings) SortResult {
	var opts []Option
	if community != nil {
		opts = append(opts, WithCommunityRules(community))
	}
	if user != nil {
		opts = append(opts, WithUserRules(user))
	}
	return SortWithOptions(activeIDs, mods, settings, opts...)
}

// Option 控制排序输入。
type Option func(*sortConfig)

type sortConfig struct {
	community *RulesFile
	user      *RulesFile
}

// WithCommunityRules 设置社区规则。
func WithCommunityRules(rf *RulesFile) Option {
	return func(c *sortConfig) { c.community = rf }
}

// WithUserRules 设置用户规则。
func WithUserRules(rf *RulesFile) Option {
	return func(c *sortConfig) { c.user = rf }
}

// SortWithOptions 是 Sort 的可选配置版本。
func SortWithOptions(activeIDs []string, mods []*rimworld.Mod, settings RuleSettings, opts ...Option) SortResult {
	cfg := &sortConfig{}
	for _, o := range opts {
		o(cfg)
	}
	col := &Collector{
		Mods:      mods,
		Active:    activeIDs,
		Community: cfg.community,
		User:      cfg.user,
		Settings:  settings,
	}
	rules := col.Collect()
	tiers := AssignTiers(activeIDs, rules)

	// 去重后的当前顺序（规范化基础 ID）。rawByKey 记住每个基础 ID 在启用列表中的
	// 原始写法，输出时原样保留（包括 _steam 后缀与大小写）。
	pos := map[string]int{}
	var order []string
	rawByKey := map[string]string{}
	for _, raw := range activeIDs {
		trimmed := strings.TrimSpace(raw)
		key := normalizeID(trimmed)
		if key == "" {
			continue
		}
		if _, ok := pos[key]; ok {
			continue
		}
		pos[key] = len(order)
		order = append(order, key)
		rawByKey[key] = trimmed
	}
	toRaw := func(keys []string) []string {
		out := make([]string, len(keys))
		for i, k := range keys {
			if raw, ok := rawByKey[k]; ok {
				out[i] = raw
			} else {
				out[i] = k
			}
		}
		return out
	}

	res := SortResult{AppliedTiers: tiers}
	tierOf := map[string]int{}
	for _, id := range order {
		switch {
		case containsStr(tiers.Tier0, id):
			tierOf[id] = 0
		case containsStr(tiers.Tier1, id):
			tierOf[id] = 1
		case containsStr(tiers.Tier3, id):
			tierOf[id] = 3
		default:
			tierOf[id] = 2
		}
	}

	// 第 0 层固定顺序作为硬约束边：排在前面的必须在后面的之前。
	for i := 0; i < len(TierZeroOrder); i++ {
		for j := i + 1; j < len(TierZeroOrder); j++ {
			from, to := TierZeroOrder[i], TierZeroOrder[j]
			if !containsStr(order, from) || !containsStr(order, to) {
				continue
			}
			rr := rules[from]
			if rr == nil {
				continue
			}
			rr.Order = append(rr.Order, OrderRule{
				From: from, To: to, Kind: "tier0", Force: true, Source: SourceNative,
			})
		}
	}

	// 逐层排序。
	var finalOrder []string
	for _, tierIdx := range []int{0, 1, 2, 3} {
		var members []string
		for _, id := range order {
			if tierOf[id] == tierIdx {
				members = append(members, id)
			}
		}
		if len(members) == 0 {
			continue
		}
		memberSet := map[string]bool{}
		for _, id := range members {
			memberSet[id] = true
		}
		layer, cycles, unresolved := sortLayer(members, memberSet, pos, rules, settings)
		finalOrder = append(finalOrder, layer...)
		res.Cycles = append(res.Cycles, cycles...)
		res.Unresolved = append(res.Unresolved, unresolved...)
	}
	// 兜底：把任何遗漏的 ID 按原顺序附上（防御性，不应发生）。
	for _, id := range order {
		if !containsStr(finalOrder, id) {
			finalOrder = append(finalOrder, id)
		}
	}
	res.Order = toRaw(finalOrder)
	return res
}

func containsStr(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// sortLayer 在层内执行带优先级的 Kahn 拓扑排序，并用加权破环处理环。
func sortLayer(members []string, memberSet map[string]bool, pos map[string]int, rules map[string]*ResolvedRules, settings RuleSettings) ([]string, []CycleInfo, []UnresolvedEdge) {
	// 收集层内边，合并同一方向的规则（保留权重最高的生效规则作为代表，同时保留所有来源）。
	type edge struct {
		from, to string
		rule     OrderRule
		weight   int64
	}
	edges := map[string]*edge{}
	edgeKey := func(from, to string) string { return from + "\x00" + to }
	addRule := func(rule OrderRule) {
		if rule.From == "" || rule.To == "" || rule.From == rule.To {
			return
		}
		if !memberSet[rule.From] || !memberSet[rule.To] {
			return
		}
		k := edgeKey(rule.From, rule.To)
		w := weightOf(settings, rule)
		if cur, ok := edges[k]; ok {
			// 同方向多条规则，保留权重最高的作为代表（被覆盖来源保留在 Shadowed）。
			if w > cur.weight {
				cur.weight = w
				cur.rule = rule
			}
			return
		}
		edges[k] = &edge{from: rule.From, to: rule.To, rule: rule, weight: w}
	}
	for _, id := range members {
		rr := rules[id]
		if rr == nil {
			continue
		}
		for _, rule := range rr.Order {
			addRule(rule)
		}
	}

	var cycles []CycleInfo
	var unresolved []UnresolvedEdge

	// 破环：反复寻找环，删除环上权重最小的边，平手按包名稳定。
	for {
		adj := map[string][]string{}
		for _, e := range edges {
			adj[e.from] = append(adj[e.from], e.to)
		}
		for from := range adj {
			sort.Strings(adj[from])
		}
		cycle := findCycle(members, adj)
		if len(cycle) == 0 {
			break
		}
		type cand struct {
			from, to string
			weight   int64
		}
		var cands []cand
		for i := 0; i < len(cycle); i++ {
			u := cycle[i]
			v := cycle[(i+1)%len(cycle)]
			e := edges[edgeKey(u, v)]
			if e == nil {
				continue
			}
			cands = append(cands, cand{u, v, e.weight})
		}
		if len(cands) == 0 {
			break
		}
		sort.SliceStable(cands, func(i, j int) bool {
			if cands[i].weight != cands[j].weight {
				return cands[i].weight < cands[j].weight
			}
			if cands[i].from != cands[j].from {
				return cands[i].from < cands[j].from
			}
			return cands[i].to < cands[j].to
		})
		chosen := cands[0]
		e := edges[edgeKey(chosen.from, chosen.to)]
		ue := UnresolvedEdge{
			From: chosen.from, To: chosen.to, Weight: e.weight,
			Kind: e.rule.Kind, Source: e.rule.Source, Force: e.rule.Force, Comment: e.rule.Comment,
		}
		// 记录完整环路径（按环顺序）与各边规则，必须先于删除边采集。
		info := CycleInfo{Path: append([]string(nil), cycle...), Chosen: ue}
		for i := 0; i < len(cycle); i++ {
			u := cycle[i]
			v := cycle[(i+1)%len(cycle)]
			if ce := edges[edgeKey(u, v)]; ce != nil {
				info.Rules = append(info.Rules, UnresolvedEdge{
					From: u, To: v, Weight: ce.weight, Kind: ce.rule.Kind, Source: ce.rule.Source, Force: ce.rule.Force, Comment: ce.rule.Comment,
				})
			}
		}
		delete(edges, edgeKey(chosen.from, chosen.to))
		unresolved = append(unresolved, ue)
		cycles = append(cycles, info)
	}

	// 带优先级的 Kahn：候选集中取在当前顺序里最靠前的。
	indeg := map[string]int{}
	out := map[string][]string{}
	for _, e := range edges {
		out[e.from] = append(out[e.from], e.to)
		indeg[e.to]++
	}
	priority := func(id string) int {
		if p, ok := pos[id]; ok {
			return p
		}
		return 1 << 30
	}
	var ready []string
	for _, id := range members {
		if indeg[id] == 0 {
			ready = append(ready, id)
		}
	}
	var layer []string
	for len(ready) > 0 {
		sort.SliceStable(ready, func(i, j int) bool {
			pi, pj := priority(ready[i]), priority(ready[j])
			if pi != pj {
				return pi < pj
			}
			return ready[i] < ready[j]
		})
		cur := ready[0]
		ready = ready[1:]
		layer = append(layer, cur)
		for _, next := range out[cur] {
			indeg[next]--
			if indeg[next] == 0 {
				ready = append(ready, next)
			}
		}
	}
	if len(layer) != len(members) {
		// 防御：破环后不应残留未输出节点，按当前顺序补上。
		for _, id := range members {
			if !containsStr(layer, id) {
				layer = append(layer, id)
			}
		}
	}
	return layer, cycles, unresolved
}

// findCycle 在邻接表中寻找一个环，返回按环顺序排列的节点列表；无环返回 nil。
// 节点按字典序遍历，保证结果稳定。
func findCycle(nodes []string, adj map[string][]string) []string {
	state := map[string]int{} // 0 未访问, 1 访问中, 2 完成
	var stack []string
	var cycle []string
	var dfs func(u string) bool
	dfs = func(u string) bool {
		state[u] = 1
		stack = append(stack, u)
		neighbors := append([]string(nil), adj[u]...)
		sort.Strings(neighbors)
		for _, v := range neighbors {
			switch state[v] {
			case 0:
				if dfs(v) {
					return true
				}
			case 1:
				idx := -1
				for i, s := range stack {
					if s == v {
						idx = i
						break
					}
				}
				if idx >= 0 {
					cycle = append([]string(nil), stack[idx:]...)
					return true
				}
			}
		}
		stack = stack[:len(stack)-1]
		state[u] = 2
		return false
	}
	sorted := append([]string(nil), nodes...)
	sort.Strings(sorted)
	for _, n := range sorted {
		if state[n] == 0 {
			if dfs(n) {
				break
			}
		}
	}
	return cycle
}

// String 便于调试输出。
func (r SortResult) String() string {
	return fmt.Sprintf("order=%s unresolved=%d cycles=%d", strings.Join(r.Order, ","), len(r.Unresolved), len(r.Cycles))
}

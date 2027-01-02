package reconciliation

// MatchItem describes one source item and its candidate native transaction ids.
type MatchItem struct {
	Key                string
	CandidateIds       []int64
	StrongCandidateIds map[int64]bool
}

// MatchDecision is the global assignment result of one source item.
type MatchDecision struct {
	Group      string
	MatchedId  int64
	MatchedIds []int64
	Reason     string
}

func kuhnMatch(adj [][]int, candidateCount int) []int {
	matchCandidate := make([]int, candidateCount)
	for i := range matchCandidate {
		matchCandidate[i] = -1
	}
	var try func(item int, seen []bool) bool
	try = func(item int, seen []bool) bool {
		for _, candidate := range adj[item] {
			if seen[candidate] {
				continue
			}
			seen[candidate] = true
			if matchCandidate[candidate] == -1 || try(matchCandidate[candidate], seen) {
				matchCandidate[candidate] = item
				return true
			}
		}
		return false
	}
	for item := range adj {
		seen := make([]bool, candidateCount)
		try(item, seen)
	}
	return matchCandidate
}

func maxMatchingSize(adj [][]int, candidateCount int) int {
	matchCandidate := kuhnMatch(adj, candidateCount)
	size := 0
	for _, item := range matchCandidate {
		if item >= 0 {
			size++
		}
	}
	return size
}

func withoutEdge(adj [][]int, item int, candidate int) [][]int {
	clone := make([][]int, len(adj))
	for i := range adj {
		clone[i] = make([]int, 0, len(adj[i]))
		for _, edge := range adj[i] {
			if i == item && edge == candidate {
				continue
			}
			clone[i] = append(clone[i], edge)
		}
	}
	return clone
}

// ResolveExactMatchGroups performs one-to-one allocation for items with exact
// candidate transactions. A connected competition group with more than one item
// or candidate is only auto-merged when the maximum matching is unique and every
// matched edge has strong evidence. Otherwise the whole group goes to question.
func ResolveExactMatchGroups(items []MatchItem) map[string]MatchDecision {
	itemByKey := make(map[string]int)
	candidateIdIndex := make(map[int64]int)
	candidateIds := make([]int64, 0)
	adj := make([][]int, 0, len(items))
	for index, item := range items {
		if len(item.CandidateIds) == 0 {
			continue
		}
		itemByKey[item.Key] = len(adj)
		edges := make([]int, 0, len(item.CandidateIds))
		seen := make(map[int]bool)
		for _, candidateId := range item.CandidateIds {
			candidateIndex, exists := candidateIdIndex[candidateId]
			if !exists {
				candidateIndex = len(candidateIds)
				candidateIdIndex[candidateId] = candidateIndex
				candidateIds = append(candidateIds, candidateId)
			}
			if !seen[candidateIndex] {
				seen[candidateIndex] = true
				edges = append(edges, candidateIndex)
			}
		}
		adj = append(adj, edges)
		_ = index
	}
	// Rebuild a compact item list in the same order as adj.
	keysByItemIndex := make([]string, len(adj))
	for key, index := range itemByKey {
		keysByItemIndex[index] = key
	}
	// Keep one representative MatchItem per item index.
	itemByIndex := make([]MatchItem, len(adj))
	for _, item := range items {
		if index, exists := itemByKey[item.Key]; exists {
			itemByIndex[index] = item
		}
	}

	result := make(map[string]MatchDecision)
	itemVisited := make([]bool, len(adj))
	itemCandidates := make([][]int, len(adj))
	candidateItems := make([][]int, len(candidateIds))
	for itemIndex, edges := range adj {
		for _, candidateIndex := range edges {
			itemCandidates[itemIndex] = append(itemCandidates[itemIndex], candidateIndex)
			candidateItems[candidateIndex] = append(candidateItems[candidateIndex], itemIndex)
		}
	}
	for start := 0; start < len(adj); start++ {
		if itemVisited[start] {
			continue
		}
		componentItems := make([]int, 0)
		componentCandidates := make([]int, 0)
		candidateVisited := make([]bool, len(candidateIds))
		queue := []int{start}
		itemVisited[start] = true
		for len(queue) > 0 {
			itemIndex := queue[0]
			queue = queue[1:]
			componentItems = append(componentItems, itemIndex)
			for _, candidateIndex := range itemCandidates[itemIndex] {
				if candidateVisited[candidateIndex] {
					continue
				}
				candidateVisited[candidateIndex] = true
				componentCandidates = append(componentCandidates, candidateIndex)
				for _, otherItem := range candidateItems[candidateIndex] {
					if !itemVisited[otherItem] {
						itemVisited[otherItem] = true
						queue = append(queue, otherItem)
					}
				}
			}
		}
		if len(componentItems) == 1 && len(componentCandidates) == 1 {
			key := keysByItemIndex[componentItems[0]]
			result[key] = MatchDecision{Group: GroupMerge, MatchedId: candidateIds[componentCandidates[0]]}
			continue
		}
		localIndex := make(map[int]int, len(componentItems))
		for local, global := range componentItems {
			localIndex[global] = local
		}
		componentLocalCandidate := make(map[int]int, len(componentCandidates))
		for local, global := range componentCandidates {
			componentLocalCandidate[global] = local
		}
		localAdj := make([][]int, len(componentItems))
		for local, global := range componentItems {
			for _, candidateIndex := range itemCandidates[global] {
				localAdj[local] = append(localAdj[local], componentLocalCandidate[candidateIndex])
			}
		}
		if maxMatchingSize(localAdj, len(componentCandidates)) < len(componentItems) {
			reason := "同额候选竞争无法完成一对一匹配，需人工裁决"
			for _, globalItem := range componentItems {
				result[keysByItemIndex[globalItem]] = MatchDecision{Group: GroupQuestion, Reason: reason, MatchedIds: candidateIdsForItem(adj[globalItem], candidateIds)}
			}
			continue
		}
		matchCandidate := kuhnMatch(localAdj, len(componentCandidates))
		matchedByLocalItem := make([]int, len(componentItems))
		for i := range matchedByLocalItem {
			matchedByLocalItem[i] = -1
		}
		for localCandidate, localItem := range matchCandidate {
			if localItem >= 0 {
				matchedByLocalItem[localItem] = localCandidate
			}
		}
		unique := true
		for localItem, localCandidate := range matchedByLocalItem {
			if localCandidate < 0 {
				unique = false
				break
			}
			if maxMatchingSize(withoutEdge(localAdj, localItem, localCandidate), len(componentCandidates)) == len(componentItems) {
				unique = false
				break
			}
		}
		if !unique {
			reason := "存在等价匹配方案，同额竞争待核"
			for _, globalItem := range componentItems {
				result[keysByItemIndex[globalItem]] = MatchDecision{Group: GroupQuestion, Reason: reason, MatchedIds: candidateIdsForItem(adj[globalItem], candidateIds)}
			}
			continue
		}
		allStrong := true
		for localItem, localCandidate := range matchedByLocalItem {
			globalItem := componentItems[localItem]
			globalCandidate := componentCandidates[localCandidate]
			item := itemByIndex[globalItem]
			if item.StrongCandidateIds == nil || !item.StrongCandidateIds[candidateIds[globalCandidate]] {
				allStrong = false
				break
			}
		}
		if !allStrong {
			reason := "唯一匹配缺少充分证据，需人工确认"
			for _, globalItem := range componentItems {
				result[keysByItemIndex[globalItem]] = MatchDecision{Group: GroupQuestion, Reason: reason, MatchedIds: candidateIdsForItem(adj[globalItem], candidateIds)}
			}
			continue
		}
		for localItem, localCandidate := range matchedByLocalItem {
			globalItem := componentItems[localItem]
			globalCandidate := componentCandidates[localCandidate]
			result[keysByItemIndex[globalItem]] = MatchDecision{Group: GroupMerge, MatchedId: candidateIds[globalCandidate]}
		}
	}
	return result
}

func candidateIdsForItem(edges []int, candidateIds []int64) []int64 {
	result := make([]int64, 0, len(edges))
	for _, edge := range edges {
		result = append(result, candidateIds[edge])
	}
	return result
}

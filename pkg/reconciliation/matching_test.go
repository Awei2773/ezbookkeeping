package reconciliation

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestResolveExactMatchGroupsCompetition(t *testing.T) {
	decisions := ResolveExactMatchGroups([]MatchItem{
		{Key: "a", CandidateIds: []int64{1, 2}},
		{Key: "b", CandidateIds: []int64{1, 2}},
	})
	assert.Equal(t, GroupQuestion, decisions["a"].Group)
	assert.Equal(t, GroupQuestion, decisions["b"].Group)
	assert.Contains(t, decisions["a"].Reason, "竞争")
}

func TestResolveExactMatchGroupsUniqueAssignment(t *testing.T) {
	decisions := ResolveExactMatchGroups([]MatchItem{
		{Key: "a", CandidateIds: []int64{1, 2}, StrongCandidateIds: map[int64]bool{1: true, 2: true}},
		{Key: "b", CandidateIds: []int64{1}, StrongCandidateIds: map[int64]bool{1: true}},
	})
	assert.Equal(t, GroupMerge, decisions["a"].Group)
	assert.Equal(t, int64(2), decisions["a"].MatchedId)
	assert.Equal(t, GroupMerge, decisions["b"].Group)
	assert.Equal(t, int64(1), decisions["b"].MatchedId)

	weak := ResolveExactMatchGroups([]MatchItem{
		{Key: "a", CandidateIds: []int64{1, 2}},
		{Key: "b", CandidateIds: []int64{1}},
	})
	assert.Equal(t, GroupQuestion, weak["a"].Group)
	assert.Equal(t, GroupQuestion, weak["b"].Group)
}

func TestResolveExactMatchGroupsSingleCandidate(t *testing.T) {
	decisions := ResolveExactMatchGroups([]MatchItem{
		{Key: "a", CandidateIds: []int64{9}},
		{Key: "b", CandidateIds: []int64{8}},
	})
	assert.Equal(t, GroupMerge, decisions["a"].Group)
	assert.Equal(t, int64(9), decisions["a"].MatchedId)
	assert.Equal(t, GroupMerge, decisions["b"].Group)
	assert.Equal(t, int64(8), decisions["b"].MatchedId)
}

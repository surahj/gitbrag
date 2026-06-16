package clustering

import (
	"testing"

	"github.com/odebodeopeyemi/gitbrag/internal/model"
)

func acc(title, repo string) model.Accomplishment {
	return model.Accomplishment{
		Title:        title,
		Significance: "notable",
		Confidence:   0.9,
		Cluster: model.Cluster{
			Repos: []string{"/repos/" + repo},
		},
	}
}

func TestGroupAccomplishments_IdenticalTitles(t *testing.T) {
	accs := []model.Accomplishment{
		acc("Report Generation for Deposits and Withdrawals", "modempay-service"),
		acc("Report Generation for Deposits and Withdrawals", "monime-service"),
		acc("Report Generation for Deposits and Withdrawals", "pawapay-service"),
		acc("Loyalty Management System", "rewards-service"),
	}
	groups := GroupAccomplishments(accs)
	if len(groups) != 2 {
		t.Fatalf("expected 2 groups, got %d", len(groups))
	}
	var big, small int
	for _, g := range groups {
		switch len(g) {
		case 3:
			big++
		case 1:
			small++
		default:
			t.Fatalf("unexpected group size %d", len(g))
		}
	}
	if big != 1 || small != 1 {
		t.Fatalf("expected 1 group of 3 and 1 singleton, got big=%d small=%d", big, small)
	}
}

func TestGroupAccomplishments_SimilarTitles(t *testing.T) {
	// "Transition to gRPC Communication" vs "gRPC Communication for Casino Service"
	// significant words: {transition,grpc,communication} vs {grpc,communication,casino}
	// Jaccard = 2/4 = 0.5 ≥ 0.4
	accs := []model.Accomplishment{
		acc("Transition to gRPC Communication", "evolution-service"),
		acc("gRPC Communication for Casino Service", "uroc-service"),
		acc("Loyalty Management System", "rewards-service"),
	}
	groups := GroupAccomplishments(accs)
	if len(groups) != 2 {
		t.Fatalf("expected 2 groups (1 merged pair + 1 singleton), got %d", len(groups))
	}
	var pair, singleton int
	for _, g := range groups {
		switch len(g) {
		case 2:
			pair++
		case 1:
			singleton++
		}
	}
	if pair != 1 || singleton != 1 {
		t.Fatalf("expected 1 pair and 1 singleton, got pair=%d singleton=%d", pair, singleton)
	}
}

func TestGroupAccomplishments_NoMergeWithinRepo(t *testing.T) {
	// Same title, same repo — must NOT merge (distinct themes in one repo).
	accs := []model.Accomplishment{
		acc("Free Spin Queue Setup", "pragmaticplay-service"),
		acc("Free Spin Queue Setup", "pragmaticplay-service"),
	}
	groups := GroupAccomplishments(accs)
	if len(groups) != 2 {
		t.Fatalf("expected 2 singletons for same-repo same-title, got %d groups", len(groups))
	}
}

func TestGroupAccomplishments_NoFalsePositiveGenericWords(t *testing.T) {
	// "Account Management API" vs "Affiliate Management API":
	// after stop-word removal: {account} vs {affiliate} → Jaccard = 0
	accs := []model.Accomplishment{
		acc("Account Management API", "fnb-service"),
		acc("Affiliate Management API", "affiliate-service"),
	}
	groups := GroupAccomplishments(accs)
	if len(groups) != 2 {
		t.Fatalf("expected 2 singletons, got %d groups", len(groups))
	}
}

func TestGroupAccomplishments_FreeSpinAcrossProviders(t *testing.T) {
	// Same pattern rolled out to multiple casino providers.
	accs := []model.Accomplishment{
		acc("Free Spin Queue Setup", "booming-service"),
		acc("Free Spin Queue Setup", "pragmaticplay-service"),
		acc("Loyalty Management System", "rewards-service"),
	}
	groups := GroupAccomplishments(accs)
	if len(groups) != 2 {
		t.Fatalf("expected 2 groups, got %d", len(groups))
	}
}

func TestGroupAccomplishments_Empty(t *testing.T) {
	if got := GroupAccomplishments(nil); got != nil {
		t.Fatalf("expected nil for empty input, got %v", got)
	}
}

func TestGroupAccomplishments_Single(t *testing.T) {
	accs := []model.Accomplishment{acc("Loyalty Management System", "rewards-service")}
	groups := GroupAccomplishments(accs)
	if len(groups) != 1 || len(groups[0]) != 1 {
		t.Fatalf("expected 1 singleton group, got %v", groups)
	}
}

func TestMaxSignificance(t *testing.T) {
	group := []model.Accomplishment{
		{Significance: "routine"},
		{Significance: "notable"},
		{Significance: "routine"},
	}
	if got := MaxSignificance(group); got != "notable" {
		t.Fatalf("expected notable, got %q", got)
	}
	group[1].Significance = "headline"
	if got := MaxSignificance(group); got != "headline" {
		t.Fatalf("expected headline, got %q", got)
	}
}

func TestAverageConfidence(t *testing.T) {
	group := []model.Accomplishment{
		{Confidence: 0.9},
		{Confidence: 0.7},
	}
	if got := AverageConfidence(group); got != 0.8 {
		t.Fatalf("expected 0.8, got %v", got)
	}
}

func TestMergeKeyWork_Dedup(t *testing.T) {
	group := []model.Accomplishment{
		{KeyWork: []string{"Built queue (abc)", "Added config"}},
		{KeyWork: []string{"Built queue (abc)", "Wired up RabbitMQ"}},
	}
	kw := MergeKeyWork(group)
	if len(kw) != 3 {
		t.Fatalf("expected 3 deduplicated bullets, got %d: %v", len(kw), kw)
	}
}

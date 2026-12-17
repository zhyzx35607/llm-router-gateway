package routing_playground

import "testing"

func TestSelectUsesFirstEnabledRuleAndReorderedPriority(t *testing.T) {
	store := NewMemory()
	first, err := store.Create(Rule{
		Name:    "请求模型规则",
		Enabled: true,
		Match:   Criteria{Model: "gpt-4o"},
		Model:   "fast-model",
	})
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.Create(Rule{
		Name:    "任务标签规则",
		Enabled: true,
		Match:   Criteria{Task: "coding"},
		Model:   "code-model",
	})
	if err != nil {
		t.Fatal(err)
	}

	input := Input{Model: "gpt-4o", Task: "coding"}
	selected, ok := store.Select(input)
	if !ok || selected.RuleID != first.ID || selected.Model != "fast-model" {
		t.Fatalf("first rule selected = %+v, %t, want %q to fast-model", selected, ok, first.ID)
	}

	if err := store.Reorder([]string{second.ID, first.ID}); err != nil {
		t.Fatal(err)
	}
	selected, ok = store.Select(input)
	if !ok || selected.RuleID != second.ID || selected.Model != "code-model" {
		t.Fatalf("reordered rule selected = %+v, %t, want %q to code-model", selected, ok, second.ID)
	}

	if _, err := store.SetEnabled(second.ID, false); err != nil {
		t.Fatal(err)
	}
	selected, ok = store.Select(input)
	if !ok || selected.RuleID != first.ID || selected.Model != "fast-model" {
		t.Fatalf("disabled rule selected = %+v, %t, want %q to fast-model", selected, ok, first.ID)
	}
}

func TestSelectAppliesAllConfiguredCriteriaAndLeavesUnmatchedRequestsAlone(t *testing.T) {
	store := NewMemory()
	minimum, maximum := 100, 4000
	_, err := store.Create(Rule{
		Name:    "长上下文编程",
		Enabled: true,
		Match: Criteria{
			Model:      "gpt-4o",
			Task:       "coding",
			ContextMin: &minimum,
			ContextMax: &maximum,
		},
		Model: "long-context-model",
	})
	if err != nil {
		t.Fatal(err)
	}

	selected, ok := store.Select(Input{Model: "gpt-4o", Task: "CODING", ContextLength: 1200})
	if !ok || selected.Model != "long-context-model" {
		t.Fatalf("matching request selected = %+v, %t", selected, ok)
	}

	for _, input := range []Input{
		{Model: "gpt-4o", Task: "coding", ContextLength: 99},
		{Model: "gpt-4o", Task: "coding", ContextLength: 4001},
		{Model: "gpt-4o", Task: "chat", ContextLength: 1200},
		{Model: "other-model", Task: "coding", ContextLength: 1200},
	} {
		if result, ok := store.Select(input); ok {
			t.Errorf("unmatched request %+v selected %+v", input, result)
		}
	}
}

func TestSelectReturnsCopyOfMatchCriteria(t *testing.T) {
	store := NewMemory()
	minimum, maximum := 100, 4000
	_, err := store.Create(Rule{
		Name:    "长上下文编程",
		Enabled: true,
		Match: Criteria{
			Model:      "gpt-4o",
			Task:       "coding",
			ContextMin: &minimum,
			ContextMax: &maximum,
		},
		Model: "long-context-model",
	})
	if err != nil {
		t.Fatal(err)
	}

	selected, ok := store.Select(Input{Model: "gpt-4o", Task: "coding", ContextLength: 1200})
	if !ok {
		t.Fatal("expected a matching rule")
	}
	*selected.Match.ContextMin = 1
	*selected.Match.ContextMax = 2

	rules := store.List()
	if len(rules) != 1 || *rules[0].Match.ContextMin != 100 || *rules[0].Match.ContextMax != 4000 {
		t.Fatalf("mutating selected match criteria changed stored rule: %+v", rules)
	}
}

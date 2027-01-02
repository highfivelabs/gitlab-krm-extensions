// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"slices"
	"testing"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
)

// A create GitLab refused is sent again only where its kind declares which
// answers mean that nothing was made. The kinds left out make more than the
// one object, so an error does not show that nothing ran: they wait for a
// person.
func TestGraphQLCreateRefusals(t *testing.T) {
	leftOut := []string{
		"ComplianceFramework",
		"ComplianceFrameworkFromTemplate",
		"GroupValueStreamAnalytics",
		"ProjectValueStreamAnalytics",
	}
	f, err := descriptor.Parse(Types)
	if err != nil {
		t.Fatal(err)
	}
	var without []string
	for _, k := range f.Kinds {
		if k.Create == nil || k.Create.GraphQL == nil {
			continue
		}
		r := k.Create.GraphQL.Refusals
		if r == nil {
			without = append(without, k.Kind)
			continue
		}
		if r.Source == "" || len(r.Messages) == 0 {
			t.Errorf("%s: refusals needs a source and the permission message", k.Kind)
		}
	}
	slices.Sort(without)
	if !slices.Equal(without, leftOut) {
		t.Errorf("GraphQL creates with no refusals = %v, want %v", without, leftOut)
	}
}

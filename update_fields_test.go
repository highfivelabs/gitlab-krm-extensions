// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
	"github.com/highfivelabs/krm-rest-runtime/reconciler"
)

// reconcileAgainst reconciles one object of a kind, passes times, against
// an API that h serves.
func reconcileAgainst(t *testing.T, kindName string, spec map[string]any, passes int, h http.HandlerFunc) {
	t.Helper()
	cfg, err := descriptor.Parse(Types)
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(cfg.Kinds, func(k descriptor.Kind) bool { return k.Kind == kindName })
	if index < 0 {
		t.Fatalf("no kind %s", kindName)
	}
	kind := &cfg.Kinds[index]
	server := httptest.NewServer(h)
	t.Cleanup(server.Close)

	obj := &unstructured.Unstructured{Object: map[string]any{"spec": spec}}
	obj.SetGroupVersionKind(kind.GVK())
	obj.SetName("object")
	obj.SetNamespace("default")
	conn := &unstructured.Unstructured{Object: map[string]any{
		"spec": map[string]any{"baseURL": server.URL + "/api/v4", "secretRef": map[string]any{"name": "gitlab"}},
	}}
	conn.SetGroupVersionKind(cfg.ConnectionGVK())
	conn.SetName("default")
	conn.SetNamespace("default")
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "gitlab", Namespace: "default"},
		Data:       map[string][]byte{"token": []byte("test")},
	}
	kube := fake.NewClientBuilder().WithObjects(obj, conn, secret).WithStatusSubresource(obj).Build()
	controller := &reconciler.Reconciler{Client: kube, Kind: kind, Vendor: Vendor, Connection: cfg.ConnectionGVK()}
	key := ctrl.Request{}
	key.Name, key.Namespace = obj.GetName(), obj.GetNamespace()
	for range passes {
		if _, err := controller.Reconcile(t.Context(), key); err != nil {
			t.Fatal(err)
		}
		if err := kube.Get(t.Context(), key.NamespacedName, obj); err != nil {
			t.Fatal(err)
		}
		conditions, _, _ := unstructured.NestedSlice(obj.Object, "status", "conditions")
		for _, c := range conditions {
			if m, ok := c.(map[string]any); ok && m["type"] == "Ready" && m["status"] != "True" {
				t.Fatalf("not Ready: %v", m["message"])
			}
		}
	}
}

func decode(t *testing.T, r io.Reader) map[string]any {
	t.Helper()
	body := map[string]any{}
	if err := json.NewDecoder(r).Decode(&body); err != nil {
		t.Error(err)
	}
	return body
}

func answer(t *testing.T, w http.ResponseWriter, status int, v any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		t.Error(err)
	}
}

// GitLab's create ignores the fields only its update takes. The controller
// sends them with one update after the create, then finds nothing to change.
func TestUpdateOnlyFieldsFollowTheCreate(t *testing.T) {
	for _, tc := range []struct {
		kind, path string
		create     map[string]any
		update     map[string]any
	}{
		{"Project", "/api/v4/projects", map[string]any{"name": "app", "path": "app"}, map[string]any{
			"merge_trains_enabled": true, "ci_default_git_depth": int64(20), "ci_id_token_sub_claim_components": []any{"project_path", "ref"},
		}},
		{"Group", "/api/v4/groups", map[string]any{"name": "team", "path": "team"}, map[string]any{
			"ip_restriction_ranges": "192.0.2.0/24", "prevent_forking_outside_group": true,
		}},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			have := map[string]any{"id": 7, "ip_restriction_ranges": nil}
			updates := 0
			spec := maps.Clone(tc.create)
			maps.Copy(spec, tc.update)
			reconcileAgainst(t, tc.kind, spec, 4, func(w http.ResponseWriter, r *http.Request) {
				switch r.Method + " " + r.URL.Path {
				case "POST " + tc.path:
					for field, v := range decode(t, r.Body) {
						if _, late := tc.update[field]; !late {
							have[field] = v
						}
					}
					answer(t, w, http.StatusCreated, have)
				case "GET " + tc.path + "/7":
					answer(t, w, http.StatusOK, have)
				case "PUT " + tc.path + "/7":
					updates++
					maps.Copy(have, decode(t, r.Body))
					answer(t, w, http.StatusOK, have)
				default:
					t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
					http.NotFound(w, r)
				}
			})
			if updates != 1 {
				t.Errorf("%d updates, want 1", updates)
			}
			for field := range tc.update {
				if have[field] == nil {
					t.Errorf("%s was never sent", field)
				}
			}
		})
	}
}

// Push rules that were never set: GitLab answers 404 for a group, and 200
// with null for a project. Both are made with a POST, not updated.
func TestPushRulesAreMadeWhenNeverSet(t *testing.T) {
	for _, tc := range []struct {
		kind, path string
		spec       map[string]any
		unset      func(http.ResponseWriter)
	}{
		{"GroupPushRules", "/api/v4/groups/7/push_rule", map[string]any{"groupID": "7", "prevent_secrets": true},
			func(w http.ResponseWriter) { w.WriteHeader(http.StatusNotFound) }},
		{"ProjectPushRules", "/api/v4/projects/7/push_rule", map[string]any{"projectID": "7", "prevent_secrets": true},
			func(w http.ResponseWriter) { answer(t, w, http.StatusOK, nil) }},
		{"ProjectPushRules", "/api/v4/projects/7/push_rule", map[string]any{"projectID": "7", "prevent_secrets": true},
			func(w http.ResponseWriter) { answer(t, w, http.StatusOK, "null") }},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			var have map[string]any
			var calls []string
			reconcileAgainst(t, tc.kind, tc.spec, 3, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != tc.path {
					t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
				}
				if r.Method != http.MethodGet {
					calls = append(calls, r.Method)
				}
				switch {
				case r.Method == http.MethodPost:
					have = decode(t, r.Body)
					have["id"] = 1
					answer(t, w, http.StatusCreated, have)
				case have == nil && r.Method == http.MethodGet:
					tc.unset(w)
				case have == nil:
					w.WriteHeader(http.StatusNotFound)
				default:
					answer(t, w, http.StatusOK, have)
				}
			})
			if !slices.Equal(calls, []string{http.MethodPost}) {
				t.Errorf("writes %v, want one POST", calls)
			}
		})
	}
}

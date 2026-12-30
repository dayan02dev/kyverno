package admissionpolicy

import (
	"encoding/json"
	"testing"

	"github.com/kyverno/kyverno/pkg/clients/dclient"
	engineapi "github.com/kyverno/kyverno/pkg/engine/api"
	kubeutils "github.com/kyverno/kyverno/pkg/utils/kube"
	"gotest.tools/v3/assert"
	admissionregistrationv1 "k8s.io/api/admissionregistration/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	kubefake "k8s.io/client-go/kubernetes/fake"
)

// Test_Validate_ParamSelectorMatchesNoParams covers the client-backed path the reports controller
// uses: with parameterNotFoundAction Allow, a paramRef.selector that selects no parameter
// resource is a supported outcome, so the binding must be skipped instead of indexing an empty
// parameter list.
func Test_Validate_ParamSelectorMatchesNoParams(t *testing.T) {
	rawPolicy := []byte(`{
  "apiVersion": "admissionregistration.k8s.io/v1",
  "kind": "ValidatingAdmissionPolicy",
  "metadata": {"name": "max-replicas"},
  "spec": {
    "paramKind": {"apiVersion": "v1", "kind": "ConfigMap"},
    "matchConstraints": {
      "resourceRules": [{
        "apiGroups": ["apps"],
        "apiVersions": ["v1"],
        "operations": ["CREATE", "UPDATE"],
        "resources": ["deployments"]
      }]
    },
    "validations": [{"expression": "object.spec.replicas <= int(params.data.max)"}]
  }
}`)
	rawResource := []byte(`{
  "apiVersion": "apps/v1",
  "kind": "Deployment",
  "metadata": {"name": "web", "namespace": "default"},
  "spec": {"replicas": 3}
}`)

	var policy admissionregistrationv1.ValidatingAdmissionPolicy
	assert.NilError(t, json.Unmarshal(rawPolicy, &policy))
	allow := admissionregistrationv1.AllowAction
	binding := admissionregistrationv1.ValidatingAdmissionPolicyBinding{
		ObjectMeta: metav1.ObjectMeta{Name: "max-replicas"},
		Spec: admissionregistrationv1.ValidatingAdmissionPolicyBindingSpec{
			PolicyName:        policy.Name,
			ValidationActions: []admissionregistrationv1.ValidationAction{admissionregistrationv1.Deny},
			ParamRef: &admissionregistrationv1.ParamRef{
				Selector:                &metav1.LabelSelector{MatchLabels: map[string]string{"does-not-match": "true"}},
				ParameterNotFoundAction: &allow,
			},
		},
	}
	resource, err := kubeutils.BytesToUnstructured(rawResource)
	assert.NilError(t, err)
	gvr := schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}

	cm := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "v1",
		"kind":       "ConfigMap",
		"metadata":   map[string]any{"name": "limits", "namespace": "default"},
		"data":       map[string]any{"max": "1"},
	}}
	scheme := runtime.NewScheme()
	scheme.AddKnownTypeWithName(schema.GroupVersionKind{Version: "v1", Kind: "ConfigMap"}, &unstructured.Unstructured{})
	scheme.AddKnownTypeWithName(schema.GroupVersionKind{Version: "v1", Kind: "ConfigMapList"}, &unstructured.UnstructuredList{})
	dyn := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(
		scheme,
		map[schema.GroupVersionResource]string{{Version: "v1", Resource: "configmaps"}: "ConfigMapList"},
		cm,
	)
	kube := kubefake.NewSimpleClientset(&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "default"}})
	client := dclient.NewFakeClientWithDisco(dyn, kube, namespacedDisco{dclient.NewFakeDiscoveryClient(nil)})

	data := engineapi.NewValidatingAdmissionPolicyData(&policy, binding)
	er, err := Validate(data, *resource, resource.GroupVersionKind(), gvr, nil, client, nil, false)
	assert.NilError(t, err)
	assert.Equal(t, len(er.PolicyResponse.Rules), 0)
}

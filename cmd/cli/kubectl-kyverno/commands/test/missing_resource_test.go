package test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

const missingResourcePolicy = `apiVersion: policies.kyverno.io/v1beta1
kind: ValidatingPolicy
metadata:
  name: check-deployment-labels
spec:
  matchConstraints:
    resourceRules:
    - apiGroups:   ["apps"]
      apiVersions: ["v1"]
      operations:  ["CREATE", "UPDATE"]
      resources:   ["deployments"]
  validations:
    - expression: "has(object.metadata.labels) && object.metadata.labels['env'] == 'prod'"
      message: "Deployment labels must be env=prod"
`

const missingResourceDeployment = `apiVersion: apps/v1
kind: Deployment
metadata:
  name: bad-deployment
  labels:
    env: testing
spec:
  selector:
    matchLabels:
      app: nginx
  template:
    metadata:
      labels:
        app: nginx
    spec:
      containers:
      - name: nginx
        image: nginx:latest
`

// A result that names only resources absent from the test's resources must not be
// checked against every other resource the policy matched.
func TestResultForMissingResourceDoesNotCheckOtherResources(t *testing.T) {
	cases := map[string]string{
		"only missing resource": `
  resources:
  - deployment-that-does-not-exist`,
		"one present, one missing": `
  resources:
  - bad-deployment
  - deployment-that-does-not-exist`,
		"resourceSpecs, one present, one missing": `
  resourceSpecs:
  - group: apps
    version: v1
    kind: Deployment
    namespace: default
    name: bad-deployment
  - group: apps
    version: v1
    kind: Deployment
    namespace: default
    name: deployment-that-does-not-exist`,
	}
	for name, resources := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			test := `apiVersion: cli.kyverno.io/v1alpha1
kind: Test
metadata:
  name: kyverno-test
policies:
- policy.yaml
resources:
- resource.yaml
results:
- isValidatingPolicy: true
  kind: Deployment
  policy: check-deployment-labels` + resources + `
  result: fail
`
			for file, content := range map[string]string{
				"kyverno-test.yaml": test,
				"policy.yaml":       missingResourcePolicy,
				"resource.yaml":     missingResourceDeployment,
			} {
				require.NoError(t, os.WriteFile(filepath.Join(dir, file), []byte(content), 0o600))
			}
			var out bytes.Buffer
			err := testCommandExecute(context.Background(), &out, []string{dir}, "kyverno-test.yaml", "", nil, "", "", false, false, false, false, true, false)
			require.Error(t, err, "deployment-that-does-not-exist is not a test resource, so the result must fail as not found:\n%s", out.String())
		})
	}
}

// A result that is evaluated against nothing must not be dropped silently: here the
// JSON payload is only evaluated without an operation, so a result declaring one
// produces no row at all and the run reports "0 tests passed and 0 tests failed".
func TestResultWithOperationOnJSONPayloadIsNotDropped(t *testing.T) {
	for name, resources := range map[string]string{
		"payload listed": `
  resources:
  - input.json`,
		"no resources listed": "",
	} {
		t.Run(name, func(t *testing.T) {
			testResultWithOperationOnJSONPayload(t, resources)
		})
	}
}

func testResultWithOperationOnJSONPayload(t *testing.T, resources string) {
	dir := t.TempDir()
	for file, content := range map[string]string{
		"kyverno-test.yaml": `apiVersion: cli.kyverno.io/v1alpha1
kind: Test
metadata:
  name: json-operation
policies:
- policy.yaml
jsonPayloads:
- input.json
results:
- kind: ""
  policy: require-region
  operation: UPDATE` + resources + `
  result: fail
`,
		"policy.yaml": `apiVersion: policies.kyverno.io/v1
kind: ValidatingPolicy
metadata:
  name: require-region
spec:
  evaluation:
    mode: JSON
  validationActions:
  - Deny
  validations:
  - expression: 'object.region == "west"'
    message: region must be west
`,
		"input.json": `{"region":"west"}`,
	} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, file), []byte(content), 0o600))
	}
	var out bytes.Buffer
	err := testCommandExecute(context.Background(), &out, []string{dir}, "kyverno-test.yaml", "", nil, "", "", false, false, false, false, true, false)
	require.Error(t, err, "the payload passes the policy and the result expects fail, so the run must fail:\n%s", out.String())
}

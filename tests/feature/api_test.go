package feature_test

import (
	"madong/tests"
	"testing"
)

func TestTheAPIReportsVersion(t *testing.T) {
	client := tests.New(t)

	client.GetJSON("/adminapi/version").AssertOK().
		AssertJSON(map[string]string{"app": "madong-admin", "version": "1.0.0"})
}

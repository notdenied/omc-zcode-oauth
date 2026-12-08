package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

func TestProjectKeyCopyForbiddenUsesAccessToken(t *testing.T) {
	c := credential{Site: "zai"}
	sender := &fakeSender{reply: func(r pluginapi.HTTPRequest) (pluginapi.HTTPResponse, error) {
		switch {
		case strings.HasSuffix(r.URL, "/api_keys"):
			return jsonReply(`[{"name":"zcode-api-key","apiKey":"synthetic-id"}]`), nil
		case strings.Contains(r.URL, "/copy/"):
			return pluginapi.HTTPResponse{StatusCode: 403, Body: []byte(`{"code":403,"msg":"forbidden"}`)}, nil
		case strings.HasSuffix(r.URL, "/synthetic-id/access_tokens"):
			var body map[string]string
			if err := json.Unmarshal(r.Body, &body); err != nil {
				t.Fatal(err)
			}
			if r.Method != "POST" || r.Headers.Get("Authorization") != "Bearer synthetic-business" || body["clientType"] != "zcode" {
				t.Fatal("wrong token request")
			}
			return jsonReply(`{"enable":true,"accessToken":"synthetic-project-token","expiresIn":3600,"tokenType":"Bearer"}`), nil
		}
		return pluginapi.HTTPResponse{}, fmt.Errorf("unexpected request")
	}}
	key, err := apiKeyFor(sender, &c, "Bearer synthetic-business", "org", "project", false)
	if err != nil || key != "synthetic-project-token" || c.KeyID != "synthetic-id" || c.KeyExpires < time.Now().Unix()+3500 {
		t.Fatalf("project token lookup failed: %v", err)
	}
}

func TestExpiredProjectTokenRefreshIsCached(t *testing.T) {
	c := credential{Site: "zai", Business: "synthetic-refresh", KeyOrg: "org", KeyProject: "project", KeyID: "id", KeyExpires: 1}
	original := c
	calls := 0
	sender := &fakeSender{reply: func(r pluginapi.HTTPRequest) (pluginapi.HTTPResponse, error) {
		calls++
		return jsonReply(`{"accessToken":"renewed","expiresIn":3600}`), nil
	}}
	if err := resolveProjectToken(sender, &c); err != nil {
		t.Fatal(err)
	}
	if err := resolveProjectToken(sender, &original); err != nil {
		t.Fatal(err)
	}
	if calls != 1 || c.Key != "renewed" || original.Key != "renewed" {
		t.Fatal("refresh was not shared")
	}
}

package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"
)

type projectToken struct {
	token   string
	expires int64
}

var projectTokens = struct {
	sync.Mutex
	entries map[string]projectToken
}{entries: make(map[string]projectToken)}

func issueProjectToken(sender httpSender, c credential) (string, int64, error) {
	target := c.root() + "/api/biz/v1/organization/" + url.PathEscape(c.KeyOrg) + "/projects/" + url.PathEscape(c.KeyProject) + "/api_keys/" + url.PathEscape(c.KeyID) + "/access_tokens"
	auth := "Bearer " + strings.TrimPrefix(c.Business, "Bearer ")
	raw, err := apiCall(sender, "POST", target, auth, "", nil, map[string]string{"clientType": "zcode", "clientVersion": getConfig().AppVersion})
	if err != nil {
		return "", 0, err
	}
	var data struct {
		Enable  *bool   `json:"enable"`
		Token   string  `json:"accessToken"`
		Expires float64 `json:"expiresIn"`
	}
	if json.Unmarshal(raw, &data) != nil || (data.Enable != nil && !*data.Enable) || data.Token == "" || data.Expires <= 0 {
		return "", 0, fmt.Errorf("invalid or disabled project access token")
	}
	return data.Token, time.Now().Unix() + int64(data.Expires), nil
}

func resolveProjectToken(sender httpSender, c *credential) error {
	if c.KeyID == "" {
		return nil
	}
	if c.Business == "" || c.KeyOrg == "" || c.KeyProject == "" {
		return fmt.Errorf("project token credential is incomplete; sign in again")
	}
	if c.KeyExpires > time.Now().Unix()+120 {
		return nil
	}
	projectTokens.Lock()
	defer projectTokens.Unlock()
	cacheKey := c.Site + "\x00" + c.Business + "\x00" + c.KeyOrg + "\x00" + c.KeyProject + "\x00" + c.KeyID
	if cached, ok := projectTokens.entries[cacheKey]; ok && cached.expires > time.Now().Unix()+120 {
		c.Key, c.KeyExpires = cached.token, cached.expires
		return nil
	}
	token, expires, err := issueProjectToken(sender, *c)
	if err != nil {
		return fmt.Errorf("refresh project access token: %w", err)
	}
	c.Key, c.KeyExpires = token, expires
	// Limit in-memory credentials across repeated sign-ins.
	for key, value := range projectTokens.entries {
		if value.expires <= time.Now().Unix() {
			delete(projectTokens.entries, key)
		}
	}
	projectTokens.entries[cacheKey] = projectToken{token: token, expires: expires}
	return nil
}

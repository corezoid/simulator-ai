package publicapi

import (
	"encoding/base64"
	"fmt"
	"testing"

	"github.com/corezoid/simulator-ai/internal/simfake"
)

// The share tests' workspace: member 1 (SuperAdmin 101) is the caller, 2 another owner, 3 the
// grantee, 9 a group. Graphs is template 8, Layers 7, a plain template 20.
const (
	shareMe, shareDmitry, shareAnn, shareTeam = 1, 2, 3, 9
	shareGraphs, shareLayersForm, sharePlain  = 8, 7, 20
)

var (
	shareView = simfake.Privs{View: true}
	shareEdit = simfake.Privs{View: true, Modify: true}
)

// shareWorld is a fake backend with access rules on, read as the caller; seed fills it. jwt false
// reads it with a credential that names nobody, like an API key.
func shareWorld(t *testing.T, jwt bool, seed func(*simfake.Server)) (*Client, *simfake.Server) {
	t.Helper()
	f := simfake.New()
	t.Cleanup(f.Close)
	f.Set(func(s *simfake.Server) {
		s.KB.SystemForms = map[string]int64{"Graphs": shareGraphs, "Layers": shareLayersForm}
		s.ACL = simfake.NewACL(shareMe)
		s.ACL.Members = map[int64]simfake.Member{shareMe: {SaID: 101, Nick: "Me"}, shareDmitry: {SaID: 102, Nick: "Dmitry"},
			shareAnn: {SaID: 103, Nick: "Ann", Roles: []string{"user"}}, shareTeam: {SaID: 109, Nick: "Team", Type: "group"}}
		seed(s)
	})
	authorization := "Simulator run"
	if jwt {
		authorization = "Simulator x." + base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"101","nick":"Me"}`)) + ".y"
	}
	c, err := New(Config{Origin: f.URL, Workspace: "ws", Profile: "console-full", Authorization: authorization, ShareEmails: "ask"})
	if err != nil {
		t.Fatal(err)
	}
	return c, f
}

// ownGraph seeds graph g with layer l1 and n actors a0.. on it, all the caller's.
func ownGraph(n int) func(*simfake.Server) {
	return func(s *simfake.Server) {
		s.Put("g", "Plan", shareGraphs, shareMe)
		s.Put("l1", "Main", shareLayersForm, shareMe)
		s.Link("g", "l1")
		for i := range n {
			id := fmt.Sprintf("a%d", i)
			s.Put(id, "Actor "+id, sharePlain, shareMe)
			s.Place("l1", id)
		}
	}
}

func shareOf(root string, user int64, p SharePrivs) GraphShareInput {
	return GraphShareInput{RootID: root, UserID: user, Privs: p}
}

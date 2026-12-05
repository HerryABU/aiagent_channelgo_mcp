package main

import (
	"strings"
	"testing"
)

func TestWantsHelp(t *testing.T) {
	cases := []struct {
		args []string
		want bool
	}{
		{[]string{"-help"}, true},
		{[]string{"--help"}, true},
		{[]string{"-h"}, true},
		{[]string{"help"}, true},
		{[]string{"server", "-help"}, true},
		{[]string{}, false},
		{[]string{"-version"}, false},
		{[]string{"server"}, false},
	}
	for _, c := range cases {
		if got := wantsHelp(c.args); got != c.want {
			t.Errorf("wantsHelp(%v) = %v, want %v", c.args, got, c.want)
		}
	}
}

func TestModeFromArgs(t *testing.T) {
	cases := []struct {
		args     []string
		wantMode runMode
		wantRest []string
	}{
		{[]string{}, modeServer, []string{}},
		{[]string{"-port", "19000"}, modeServer, []string{"-port", "19000"}},
		{[]string{"server", "-port", "19000"}, modeServer, []string{"-port", "19000"}},
		{[]string{"discipline", "-skip-commit"}, modeDiscipline, []string{"-skip-commit"}},
		{[]string{"--port", "19000", "tui"}, modeTUI, []string{"--port", "19000"}},
		{[]string{"cli"}, modeCLI, []string{}},
	}
	for _, c := range cases {
		mode, rest := modeFromArgs(c.args)
		if mode != c.wantMode {
			t.Errorf("modeFromArgs(%v) mode = %s, want %s", c.args, mode, c.wantMode)
		}
		if strings.Join(rest, ",") != strings.Join(c.wantRest, ",") {
			t.Errorf("modeFromArgs(%v) rest = %v, want %v", c.args, rest, c.wantRest)
		}
	}
}

func TestUsageTextListsServerFirst(t *testing.T) {
	text := usageText()
	if !strings.Contains(text, "channelgo server") {
		t.Fatal("帮助未列出 server 子命令")
	}
	if strings.Index(text, "channelgo server") > strings.Index(text, "channelgo tui") {
		t.Fatal("server 应排在其它子命令之前")
	}
	if !strings.Contains(text, "配置优先级") {
		t.Fatal("帮助未说明端口来自配置链")
	}
}

package core

import (
	"reflect"
	"strings"
	"testing"
)

func TestCondaChannelHelpers(t *testing.T) {
	data := "always_yes: true\nchannels:\n  - https://mirrors.tuna.tsinghua.edu.cn/anaconda/pkgs/main\n  - defaults\nssl_verify: true\n"
	ch := readChannels(data)
	if len(ch) != 2 || ch[0] != "https://mirrors.tuna.tsinghua.edu.cn/anaconda/pkgs/main" || ch[1] != "defaults" {
		t.Fatalf("unexpected channels: %+v", ch)
	}

	out := setChannels(data, []string{"https://mirrors.aliyun.com/anaconda/pkgs/main"})
	ch = readChannels(out)
	if len(ch) != 1 || ch[0] != "https://mirrors.aliyun.com/anaconda/pkgs/main" {
		t.Fatalf("channels not replaced: %+v", ch)
	}
	if !strings.Contains(out, "always_yes: true") || !strings.Contains(out, "ssl_verify: true") {
		t.Fatalf("other keys lost:\n%s", out)
	}

	out2 := setChannels("foo: bar\n", []string{"https://example.com"})
	if got := readChannels(out2); len(got) != 1 || got[0] != "https://example.com" {
		t.Fatalf("channels not appended:\n%s", out2)
	}
}

func TestToolsIncludeConda(t *testing.T) {
	names := map[string]bool{}
	for _, tl := range Tools() {
		names[tl.Name] = true
	}
	for _, n := range []string{"conda", "mamba", "micromamba"} {
		if !names[n] {
			t.Fatalf("missing tool %s", n)
		}
	}
}

func TestCondaBuiltInMirrors(t *testing.T) {
	want := []Mirror{
		{Name: "Tsinghua TUNA", URL: "https://mirrors.tuna.tsinghua.edu.cn/anaconda/pkgs/main"},
		{Name: "USTC", URL: "https://mirrors.ustc.edu.cn/anaconda/pkgs/main"},
		{Name: "Huawei Cloud", URL: "https://repo.huaweicloud.com/anaconda/pkgs/main"},
	}
	for _, tl := range []Tool{condaTool(), mambaTool(), micromambaTool()} {
		if !reflect.DeepEqual(tl.Mirrors, want) {
			t.Fatalf("%s mirrors = %+v, want %+v", tl.Name, tl.Mirrors, want)
		}
	}
}

package mcp

import "testing"

func TestPipelineLogDelta(t *testing.T) {
	cases := []struct {
		prev, cur string
		want      string
		replace   bool
	}{
		{"", "hello", "hello", false},
		{"hello", "hello world", " world", false},
		{"line1\n", "line1\nline2\n", "line2\n", false},
		{"abc", "abc", "", false},
		{"", "", "", false},
		// 上传进度行每次都是完整快照，不是前缀扩展 → 整段覆盖
		{"100% done", "50%", "50%", true},
		// 前缀相同但尾部回退（内容被截断）也按覆盖处理
		{"abcdef", "abc", "abc", true},
	}
	for _, c := range cases {
		got, replace := pipelineLogDelta(c.prev, c.cur)
		if got != c.want || replace != c.replace {
			t.Fatalf("pipelineLogDelta(%q, %q)=(%q,%v)，期望 (%q,%v)", c.prev, c.cur, got, replace, c.want, c.replace)
		}
	}
}

func TestEmitPipelineLogPushesDelta(t *testing.T) {
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	s := newService()
	var got []PipelineLogEvent
	s.SetEmitter(func(event string, data any) {
		if event != "pipeline:log" {
			return
		}
		ev, ok := data.(PipelineLogEvent)
		if !ok {
			t.Fatalf("事件载荷类型不对: %T", data)
		}
		got = append(got, ev)
	})
	s.emitPipelineLog("run-1", 1, 2, "", "starting\n")
	s.emitPipelineLog("run-1", 1, 2, "starting\n", "starting\ndone\n")
	s.emitPipelineLog("run-1", 1, 2, "starting\ndone\n", "starting\ndone\n")
	if len(got) != 2 {
		t.Fatalf("相同内容不应重复推送，实际 %d 条", len(got))
	}
	if got[0].Stage != 1 || got[0].Task != 2 || got[0].Text != "starting\n" || got[0].Replace {
		t.Fatalf("首条事件不正确: %+v", got[0])
	}
	if got[1].Text != "done\n" || got[1].Replace {
		t.Fatalf("增量事件应只带新增部分: %+v", got[1])
	}
}

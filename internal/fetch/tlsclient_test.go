package fetch

import (
	"strings"
	"testing"

	"github.com/Dinos0717/go-shop-toolkit/internal/config"
)

func TestLookupProfile(t *testing.T) {
	// 大小写和分隔符都要认，配置里写 "Chrome-131" 不该报错
	for _, name := range []string{"chrome_131", "Chrome_131", "chrome-131", "CHROME-131"} {
		if _, err := lookupProfile(name); err != nil {
			t.Errorf("lookupProfile(%q) 出错: %v", name, err)
		}
	}
	if _, err := lookupProfile("chrome_999"); err == nil {
		t.Error("不存在的指纹名应该报错")
	} else if !strings.Contains(err.Error(), "chrome_131") {
		t.Errorf("错误信息里应列出可选值: %v", err)
	}
}

func TestFetchClientTLSProfileSelection(t *testing.T) {
	cfg := &config.Config{Timeout: 1000000000, UserAgent: "UA"}

	// 不配指纹时走标准库
	c, err := New(cfg)
	if err != nil {
		t.Fatalf("New 出错: %v", err)
	}
	if _, ok := c.doer.(*netDoer); !ok {
		t.Errorf("默认应该用 netDoer，实际是 %T", c.doer)
	}

	// 配了指纹时走 tls-client
	c2, err := New(cfg, WithTLSProfile("chrome_131"))
	if err != nil {
		t.Fatalf("New 出错: %v", err)
	}
	if _, ok := c2.doer.(*tlsDoer); !ok {
		t.Errorf("配了 tls_profile 应该用 tlsDoer，实际是 %T", c2.doer)
	}

	// 显式传空串可以覆盖全局设置，退回标准库
	cfg.TLSProfile = "chrome_131"
	c3, err := New(cfg, WithTLSProfile(""))
	if err != nil {
		t.Fatalf("New 出错: %v", err)
	}
	if _, ok := c3.doer.(*netDoer); !ok {
		t.Errorf("显式关闭指纹应该用 netDoer，实际是 %T", c3.doer)
	}
}

func TestCheckRedirect(t *testing.T) {
	if err := checkRedirect("/pdsearch/dresses", 1); err != nil {
		t.Errorf("正常重定向不该报错: %v", err)
	}
	if err := checkRedirect("/risk/challenge", 1); err == nil {
		t.Error("重定向到风控页应该报错")
	}
	if err := checkRedirect("/pdsearch/dresses", 5); err == nil {
		t.Error("重定向次数过多应该报错")
	}
}

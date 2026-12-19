package main

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/BenedictKing/ccx/desktop/internal/backend"
	"github.com/BenedictKing/ccx/desktop/internal/uipreferences"
)

func TestTrayTextFor(t *testing.T) {
	tests := []struct {
		locale string
		want   trayText
	}{
		{uipreferences.LocaleChinese, trayTextZH},
		{uipreferences.LocaleEnglish, trayTextEN},
		{"", trayTextEN},
		{"fr", trayTextEN},
	}
	for _, tt := range tests {
		if got := trayTextFor(tt.locale); got != tt.want {
			t.Errorf("trayTextFor(%q) 返回了错误的语言文案", tt.locale)
		}
	}
}

func TestTrayTextComplete(t *testing.T) {
	for name, text := range map[string]trayText{"zh": trayTextZH, "en": trayTextEN} {
		v := reflect.ValueOf(text)
		for i := 0; i < v.NumField(); i++ {
			if v.Field(i).String() == "" {
				t.Errorf("%s 文案缺少字段 %s", name, v.Type().Field(i).Name)
			}
		}
		if got := fmt.Sprintf(text.actionFailed, "op", "boom"); !strings.Contains(got, "op") || !strings.Contains(got, "boom") {
			t.Errorf("%s actionFailed 格式串未包含操作名与错误: %q", name, got)
		}
		for field, format := range map[string]string{
			"copyFailed":        text.copyFailed,
			"readKeyFailed":     text.readKeyFailed,
			"autostartFailed":   text.autostartFailed,
			"checkUpdateFailed": text.checkUpdateFailed,
		} {
			if got := fmt.Sprintf(format, "boom"); !strings.Contains(got, "boom") || strings.Contains(got, "%!") {
				t.Errorf("%s %s 格式串异常: %q", name, field, got)
			}
		}
	}
}

func TestCurrentUILocaleFollowsSavedPreference(t *testing.T) {
	dataDir := t.TempDir()
	service := &DesktopService{manager: backend.NewManager(backend.Options{RootDir: t.TempDir(), DataDir: dataDir})}

	if err := uipreferences.Save(dataDir, uipreferences.Preferences{Locale: uipreferences.LocaleChinese, Manual: true}); err != nil {
		t.Fatalf("写入语言偏好失败: %v", err)
	}
	if got := service.currentUILocale(); got != uipreferences.LocaleChinese {
		t.Fatalf("首次读取应使用已保存的语言偏好，got %q", got)
	}

	if err := service.SaveLanguagePreference("en-US"); err != nil {
		t.Fatalf("保存语言偏好失败: %v", err)
	}
	if got := service.currentUILocale(); got != uipreferences.LocaleEnglish {
		t.Fatalf("保存后托盘语言应立即切换，got %q", got)
	}
}

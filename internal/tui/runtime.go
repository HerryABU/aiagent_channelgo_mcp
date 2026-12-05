package tui

import (
	"os"
	"time"
)

// isTerminal 判断标准输入是否为字符设备。
func isTerminal() bool {
	info, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

// newApp 组装四区布局、全局按键与定时刷新。

// autoRefresh 每 5 秒重取当前分区；输入框聚焦时暂停，避免打断输入。
func autoRefresh(b *bound, m *model, stop <-chan struct{}) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			if b.app.GetFocus() == b.ui.input {
				continue
			}
			select {
			case <-stop:
				return
			default:
				b.app.QueueUpdateDraw(func() { b.refresh() })
			}
		}
	}
}

// isTerminal 判断标准输入是否为字符设备。

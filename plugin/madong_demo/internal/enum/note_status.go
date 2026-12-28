// Package enum defines the demo plugin's first-class enum options.
package enum

import "madong/core/foundation/enums"

// NoteStatusOptions backs plugin.madong_demo.NoteStatus / sys_demo_note_status.
func NoteStatusOptions() []enums.Option {
	return []enums.Option{
		{Label: "正常", Value: 1, Color: "green"},
		{Label: "隐藏", Value: 0, Color: "gray"},
	}
}

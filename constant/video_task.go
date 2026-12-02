package constant

// IsVideoTaskAction recognizes the host's video actions and the native video
// editing actions, including the names used on older persisted tasks.
func IsVideoTaskAction(action string) bool {
	switch NormalizeTaskAction(action) {
	case TaskActionTextToVideo, TaskActionImageToVideo, TaskActionFirstTailToVideo,
		TaskActionReferenceToVideo, TaskActionRemix, "video_edit", "video_extension":
		return true
	default:
		return false
	}
}

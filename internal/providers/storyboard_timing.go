package providers

// StoryboardTiming previews the very same boundaries used by the provider
// request, before the creator commits to generating any reference images.
func StoryboardTiming(in Input, shots []M) ([]int, error) {
	in.Shot = M{"storyboard": shots}
	return storyboardPlan(in, len(shots))
}

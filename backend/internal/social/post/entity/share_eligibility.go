package entity

// CanSharePost is the ONE canonical distribution rule for a Post, shared by
// every backend channel that can hand a Post to another user or to a public
// surface (Share to Post, Share to Chat, legacy chat references, share URLs).
//
// The owner decision is absolute: a Post may be distributed only when its
// visibility is PUBLIC. Being allowed to READ a Post (CanViewPost) is a
// different question and never grants distribution rights — an owner may read
// a private Post but must not share it, and a follower may read a
// followers_only Post but must not share it.
func CanSharePost(post *Post) bool {
	return post != nil && post.Visibility == VisibilityPublic
}

// CanSharePostVisibility is the value form of [CanSharePost] for callers that
// read a visibility column directly inside their own transaction.
func CanSharePostVisibility(v Visibility) bool {
	return v == VisibilityPublic
}

package gitsource

//go:generate stringer -type=ObjectKind
type ObjectKind int

const (
	UnknownKind ObjectKind = iota
	CommitKind
	BlobKind
	TreeKind

	SymlinkKind
	DanglingSymlinkKind
	LoopingSymlinkKind
	NotDirSymlinkKind
)

var kindMap = map[string]ObjectKind{
	"commit":   CommitKind,
	"blob":     BlobKind,
	"tree":     TreeKind,
	"symlink":  SymlinkKind,
	"dangling": DanglingSymlinkKind,
	"loop":     LoopingSymlinkKind,
	"notdir":   NotDirSymlinkKind,
}

func parseKind(data string) ObjectKind {
	// 0 val is unknownKind, so missing strings will be unknownKind
	return kindMap[data]
}

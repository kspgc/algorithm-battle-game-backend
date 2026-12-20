package match

var UnitTable = map[string]struct{}{
	"th": {},
	"tw": {},
	"la": {},
	"ta": {},
}

func IsValidUnit(name string) bool {
	_, exists := UnitTable[name]
	return exists
}

package declfileschema

type ReleaseValues struct {
	Container ContainerValues `json:"container"`
}

type ContainerValues struct {
	Probes []ProbeValues `json:"probes"`
	Detail schemaDetail  `json:"detail"`
}

type ProbeValues struct {
	Command []string `json:"command"`
}

type schemaDetail struct{ Value string }

type unrelatedValue struct { // want "type unrelatedValue is used only by metadata_reader.go"
	Value string `json:"value"`
}

type splitRoot struct { // want "type splitRoot is used only by metadata_reader.go"
	Child splitChild `json:"child"`
}

type plainRoot struct {
	Children map[string]*plainChild
}

type plainChild struct {
	Value string
}

const schemaConstant = 1 // want "const schemaConstant is used only by metadata_reader.go"

var schemaVariable = 1 // want "var schemaVariable is used only by metadata_reader.go"

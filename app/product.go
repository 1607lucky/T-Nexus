package app

const ProductName = "T-Nexus"

func productMacOSBinaryNames() []string {
	return []string{ProductName}
}

func productAppBundleFileNames() []string {
	return []string{ProductName + ".app"}
}

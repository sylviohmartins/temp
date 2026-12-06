package validate

import v5 "dex/internal/shared/inventory/v5"

// summary describes the v5 inventory without implying provider availability.
// Counts represent declarative entities, not live remote resources.
type summary struct {
	Version       int `json:"version"`
	Organizations int `json:"organizations"`
	Projects      int `json:"projects"`
	Environments  int `json:"environments"`
	Contexts      int `json:"contexts"`
	Resources     int `json:"resources"`
	Connections   int `json:"connections"`
	Integrations  int `json:"integrations"`
	Bindings      int `json:"bindings"`
	Presets       int `json:"presets"`
	Policies      int `json:"policies"`
	FTPInsecure   int `json:"ftp_insecure"`
}

func summarize(catalog map[string]*v5.Inventory) summary {
	result := summary{Version: 5, Organizations: len(catalog)}
	for _, org := range catalog {
		result.Projects += len(org.Projects)
		result.Environments += len(org.Environments)
		result.Contexts += len(org.Contexts)
		result.Resources += len(org.Resources)
		result.Connections += len(org.Connections)
		result.Integrations += len(org.Integrations)
		result.Bindings += len(org.Repositories) + len(org.Logs) + len(org.Deployments) +
			len(org.Health) + len(org.Monitoring) + len(org.Releases) + len(org.Transfers)
		result.Presets += len(org.Presets)

		result.Policies += len(org.Policies)
		for _, connection := range org.Connections {
			if connection.Transport == "ftp" {
				result.FTPInsecure++
			}
		}
	}

	return result
}

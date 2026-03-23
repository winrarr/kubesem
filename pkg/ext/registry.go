package ext

type Registry struct {
	analyzers []Analyzer
}

func NewRegistry() *Registry {
	return &Registry{
		analyzers: []Analyzer{},
	}
}

func (r *Registry) Register(analyzer Analyzer) {
	r.analyzers = append(r.analyzers, analyzer)
}

func (r *Registry) Analyzers() []Analyzer {
	return append([]Analyzer(nil), r.analyzers...)
}

func (r *Registry) HintSpecs() []HintSpec {
	specs := make([]HintSpec, 0)
	for _, analyzer := range r.analyzers {
		specs = append(specs, analyzer.Describe().HintSpecs...)
	}
	StableSortHintSpecs(specs)
	return specs
}

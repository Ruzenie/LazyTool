//go:build !darwin

package search

import "context"

func NewSpotlightSearchProvider() LocalFileSearchProvider {
	return NewSpotlightSearchProviderWithOptions(SpotlightSearchOptions{})
}

func NewSpotlightSearchProviderWithOptions(SpotlightSearchOptions) LocalFileSearchProvider {
	return unsupportedSpotlightSearchProvider{}
}

type unsupportedSpotlightSearchProvider struct{}

func (unsupportedSpotlightSearchProvider) Search(context.Context, string, int) ([]LocalFileSearchResult, error) {
	return []LocalFileSearchResult{}, ErrSpotlightUnsupported
}

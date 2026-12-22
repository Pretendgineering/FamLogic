package dietary

import "strings"

// foodGroups maps a tag word to the ingredient words that belong to it. It is a
// small, honest starting list for the common allergen foodGroups; an ingredient that
// matches no tag and no group here is reported as unchecked, not as safe.
var foodGroups = map[string][]string{
	"peanut":    {"peanut", "groundnut", "satay"},
	"tree nut":  {"almond", "walnut", "cashew", "pecan", "pistachio", "hazelnut", "macadamia", "brazil nut"},
	"nut":       {"nut", "almond", "walnut", "cashew", "pecan", "pistachio", "hazelnut", "macadamia"},
	"dairy":     {"milk", "cheese", "butter", "cream", "yogurt", "yoghurt", "whey", "casein", "ghee", "custard"},
	"milk":      {"milk", "cheese", "butter", "cream", "yogurt", "yoghurt", "whey", "casein", "ghee", "custard"},
	"lactose":   {"milk", "cheese", "butter", "cream", "yogurt", "yoghurt", "whey", "ice cream"},
	"egg":       {"egg", "mayonnaise", "meringue", "aioli"},
	"gluten":    {"wheat", "flour", "bread", "pasta", "barley", "rye", "couscous", "semolina", "noodle", "breadcrumb"},
	"wheat":     {"wheat", "flour", "bread", "pasta", "couscous", "semolina", "noodle", "breadcrumb"},
	"soy":       {"soy", "tofu", "edamame", "miso", "tempeh"},
	"fish":      {"fish", "salmon", "tuna", "cod", "anchovy", "sardine", "trout", "haddock"},
	"shellfish": {"shrimp", "prawn", "crab", "lobster", "mussel", "oyster", "clam", "scallop"},
	"sesame":    {"sesame", "tahini", "hummus"},
	"pork":      {"pork", "bacon", "ham", "sausage", "pancetta", "lard", "gelatin"},
	"beef":      {"beef", "steak", "mince", "veal"},
	"meat":      {"beef", "pork", "chicken", "lamb", "turkey", "bacon", "ham", "sausage", "mince", "steak", "duck"},
	"alcohol":   {"wine", "beer", "rum", "vodka", "whisky", "sherry", "liqueur"},
}

func norm(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// matches says whether an ingredient name touches a tag label: the label appears
// in the ingredient (or the reverse), or the label names a group the ingredient
// belongs to. A "dairy-free" style suffix on the label is ignored.
func matches(ingredient, label string) bool {
	ing, l := norm(ingredient), norm(label)
	l = strings.TrimSuffix(strings.TrimSuffix(l, "-free"), " free")
	l = strings.TrimSuffix(l, "s")
	if l == "" {
		return false
	}
	if strings.Contains(ing, l) {
		return true
	}
	for g, words := range foodGroups {
		if strings.Contains(l, g) || strings.Contains(g, l) {
			for _, w := range words {
				if strings.Contains(ing, w) {
					return true
				}
			}
		}
	}
	return false
}

// knownFood says whether the ingredient is a food FamLogic recognises from the
// group lists. It is only used to separate "checked against the foodGroups" from
// "could not be placed".
func knownFood(ingredient string) bool {
	ing := norm(ingredient)
	for _, words := range foodGroups {
		for _, w := range words {
			if strings.Contains(ing, w) {
				return true
			}
		}
	}
	return false
}

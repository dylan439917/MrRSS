package freshrss

// FreshRSS names the default category in the language the account was
// created in, and the API does not mark it. These are the names FreshRSS
// 1.31 uses (gen.short.default_category in every translation).
var defaultCategoryNames = map[string]bool{
	"Uncategorized": true, "未分类": true, "未分類": true, "분류 없음": true,
	"Unkategorisiert": true, "Sans catégorie": true, "Sin categorizar": true,
	"Senza categoria": true, "Sem categoria": true, "Niet ingedeeld": true,
	"Brak kategorii": true, "Без категории": true, "Без категорії": true,
	"Без катэгорыі": true, "Nezařazeno": true, "Bez kategórie": true,
	"Kategória nélküli": true, "Luokittelematon": true, "Neklasificēts": true,
	"Be kategorijos": true, "Kategorisiz": true, "Kateqoriyasız": true,
	"Pas triat": true, "Tidak ada kategori": true, "Μη κατηγοριοποιημένα": true,
	"ללא קטגוריה": true, "دسته‌بندی‌نشده": true, "غير مصنف": true,
}

// isDefaultCategory reports whether a server category is the default one.
func isDefaultCategory(name string) bool { return defaultCategoryNames[name] }

// IsDefaultCategoryName reports whether a synced feed's local category is
// the server's default category (a local suffix such as " (FreshRSS)" is
// ignored).
func IsDefaultCategoryName(localCategory string) bool {
	return isDefaultCategory(remoteCategoryName(localCategory))
}

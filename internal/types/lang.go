package types

import "slices"

type Lang = string

const (
	LangEnglish    Lang = "en"
	LangSpanish    Lang = "es"
	LangChinese    Lang = "zh"
	LangKorean     Lang = "ko"
	LangJapanese   Lang = "ja"
	LangGerman     Lang = "de"
	LangRussian    Lang = "ru"
	LangFrench     Lang = "fr"
	LangDutch      Lang = "nl"
	LangItalian    Lang = "it"
	LangIndonesian Lang = "id"
	LangPortuguese Lang = "pt"
	LangSwedish    Lang = "sv"
	LangCzech      Lang = "cs"
	LangSlovak     Lang = "sk"
	LangPolish     Lang = "pl"
	LangRomanian   Lang = "ro"
	LangHungarian  Lang = "hu"
	LangFinnish    Lang = "fi"
	LangTurkish    Lang = "tr"
	LangDanish     Lang = "da"
	LangNorwegian  Lang = "no"
	LangBulgarian  Lang = "bg"
)

// SupportedLanguages are the actively maintained and translated languages.
var SupportedLanguages = []Lang{
	LangEnglish,
	LangKorean,
	LangJapanese,
	LangChinese,
	LangSpanish,
	LangGerman,
	LangFrench,
	LangPortuguese,
	LangRussian,
	LangDanish,
	LangPolish,
}

// LegacyLanguages are kept statically for unchanged posts and deleted when a post is modified.
var LegacyLanguages = []Lang{
	LangDutch,
	LangItalian,
	LangIndonesian,
	LangSwedish,
	LangCzech,
	LangSlovak,
	LangRomanian,
	LangHungarian,
	LangFinnish,
	LangTurkish,
	LangNorwegian,
	LangBulgarian,
}

func IsSupportedLanguage(lang Lang) bool {
	return slices.Contains(SupportedLanguages, lang)
}

func IsLegacyLanguage(lang Lang) bool {
	return slices.Contains(LegacyLanguages, lang)
}

func AllLanguages() []Lang {
	all := make([]Lang, 0, len(SupportedLanguages)+len(LegacyLanguages))
	all = append(all, SupportedLanguages...)
	all = append(all, LegacyLanguages...)
	return all
}

func FullLangName(lang Lang) string {
	switch lang {
	case LangEnglish:
		return "English"
	case LangSpanish:
		return "Spanish"
	case LangChinese:
		return "Chinese"
	case LangKorean:
		return "Korean"
	case LangJapanese:
		return "Japanese"
	case LangGerman:
		return "German"
	case LangRussian:
		return "Russian"
	case LangFrench:
		return "French"
	case LangDutch:
		return "Dutch"
	case LangItalian:
		return "Italian"
	case LangIndonesian:
		return "Indonesian"
	case LangPortuguese:
		return "Portuguese"
	case LangSwedish:
		return "Swedish"
	case LangCzech:
		return "Czech"
	case LangSlovak:
		return "Slovak"
	case LangPolish:
		return "Polish"
	case LangRomanian:
		return "Romanian"
	case LangHungarian:
		return "Hungarian"
	case LangFinnish:
		return "Finnish"
	case LangTurkish:
		return "Turkish"
	case LangDanish:
		return "Danish"
	case LangNorwegian:
		return "Norwegian"
	case LangBulgarian:
		return "Bulgarian"
	default:
		return "Unknown"
	}
}

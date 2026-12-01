package com.mmcdole.kivo.android.settings

import java.util.Locale

/** A language offered in Settings: its BCP 47 [tag] and localized [name]. */
data class LanguageOption(val tag: String, val name: String)

/** Languages by name, from the platform's locale data, as BCP 47 tags. */
fun languageOptions(locale: Locale = Locale.getDefault()): List<LanguageOption> =
    Locale.getISOLanguages()
        .map { code -> LanguageOption(Locale.forLanguageTag(code).toLanguageTag(), languageName(code, locale)) }
        .filter { it.name.isNotBlank() && it.name != it.tag }
        .distinctBy { it.name }
        .sortedBy { it.name.lowercase(locale) }

/** A BCP 47 language [tag] as a capitalized name in [locale]. */
fun languageName(tag: String, locale: Locale = Locale.getDefault()): String =
    Locale.forLanguageTag(tag).getDisplayLanguage(locale).replaceFirstChar { it.titlecase(locale) }

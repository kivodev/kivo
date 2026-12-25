package com.mmcdole.kivo.android.settings

import android.content.res.Resources
import com.mmcdole.kivo.android.platform.R
import watch.kivo.player.api.models.ClientPlatform
import java.util.Locale

/** One language entry for audio/subtitle preference pickers: BCP 47 [tag] and localized [label]. */
data class LanguageChoice(val tag: String, val label: String)

/** Languages by name, from the platform's locale data, as BCP 47 tags. */
fun languageChoices(locale: Locale): List<LanguageChoice> =
    Locale.getISOLanguages()
        .map { code -> LanguageChoice(Locale.forLanguageTag(code).toLanguageTag(), languageName(code, locale)) }
        .filter { it.label.isNotBlank() && it.label != it.tag }
        .distinctBy { it.label }
        .sortedBy { it.label.lowercase(locale) }

/** Display name of BCP 47 [tag] in [locale], capitalized. */
fun languageName(tag: String, locale: Locale): String =
    Locale.forLanguageTag(tag).getDisplayLanguage(locale).replaceFirstChar { it.titlecase(locale) }

/** A client platform name for people, such as "Android TV"; null when unknown. */
fun ClientPlatform?.label(resources: Resources): String? = when (this) {
    ClientPlatform.AndroidTv -> resources.getString(R.string.platform_android_tv)
    ClientPlatform.AppleTv -> resources.getString(R.string.platform_apple_tv)
    ClientPlatform.Roku -> resources.getString(R.string.platform_roku)
    ClientPlatform.IPhone -> resources.getString(R.string.platform_iphone)
    ClientPlatform.IPad -> resources.getString(R.string.platform_ipad)
    ClientPlatform.AndroidPhone -> resources.getString(R.string.platform_android_phone)
    ClientPlatform.Browser -> resources.getString(R.string.platform_browser)
    else -> null
}

package com.mmcdole.kivo.android

import android.content.Context

/** The interface the app shows: the TV's, or the phone's. */
enum class Ui { Tv, Mobile }

/** The TV interface on a television, as the system's UI mode says or the leanback feature shows; else the phone's. */
fun chooseUi(television: Boolean, leanback: Boolean): Ui = if (isTvDevice(television, leanback)) Ui.Tv else Ui.Mobile

/** The interface for this device. */
fun chooseUi(context: Context): Ui = if (isTvDevice(context)) Ui.Tv else Ui.Mobile

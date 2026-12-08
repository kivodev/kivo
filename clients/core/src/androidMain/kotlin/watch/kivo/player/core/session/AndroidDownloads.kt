package watch.kivo.player.core.session

import app.cash.sqldelight.db.QueryResult
import app.cash.sqldelight.db.SqlDriver
import app.cash.sqldelight.db.SqlSchema
import watch.kivo.player.core.downloads.DownloadTransport
import watch.kivo.player.core.downloads.FileDownloadDisk
import watch.kivo.player.core.downloads.db.DownloadDatabase

/**
 * Downloads on an Android phone or tablet: the download store on the
 * driver [driver] makes for its schema (the app's `AndroidSqliteDriver`, or
 * a test's), the files in [folder], a folder of the app's own that only
 * downloads use, and [transport]'s transfers.
 */
fun androidDownloads(
    folder: String,
    transport: DownloadTransport,
    driver: (SqlSchema<QueryResult.Value<Unit>>) -> SqlDriver,
): DownloadDevice = DownloadDevice(driver(DownloadDatabase.Schema), FileDownloadDisk(folder), transport)

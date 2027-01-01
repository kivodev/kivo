package watch.kivo.player.core.downloads

import app.cash.sqldelight.driver.jdbc.sqlite.JdbcSqliteDriver
import watch.kivo.player.core.downloads.db.DownloadDatabase
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

/** Download stores that released apps left on devices open in this one, with their downloads. */
class DownloadSchemaTest {
    /** The schema versions released: 5 up to 0.5.1, 1 from 0.6.0 to 0.7.2. */
    private val released = listOf(1L, 5L)

    @Test
    fun theSchemaIsNewerThanEveryReleasedOne() {
        // The platforms' drivers refuse to open a store newer than the app's schema.
        assertTrue(DownloadDatabase.Schema.version > released.max(), "version ${DownloadDatabase.Schema.version}")
    }

    @Test
    fun aReleasedStoreKeepsItsDownloads() {
        for (version in released) for (serverCheck in listOf(true, false)) {
            val driver = JdbcSqliteDriver(JdbcSqliteDriver.IN_MEMORY)
            // The released stores have today's download tables; some also have server_check.
            DownloadDatabase.Schema.create(driver)
            if (serverCheck) driver.execute(null, "CREATE TABLE server_check (server_id TEXT NOT NULL PRIMARY KEY)", 0)
            driver.execute(
                null,
                "INSERT INTO download (id, server_id, account_id, work_id, quality, state, plan, work, title, kind, size_bytes, created_at) " +
                    "VALUES ('d1', 's1', 'u1', 'w1', 'high', 'ready', '{}', '{}', 'Heat', 'movie', 1, 1)",
                0,
            )

            DownloadDatabase.Schema.migrate(driver, version, DownloadDatabase.Schema.version)

            val kept = DownloadDatabase(driver).downloadsQueries.downloadByWork("s1", "u1", "w1").executeAsOneOrNull()
            assertEquals("Heat", kept?.title, "from version $version, server_check $serverCheck")
            driver.close()
        }
    }
}

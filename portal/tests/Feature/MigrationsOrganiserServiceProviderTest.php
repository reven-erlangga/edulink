<?php

namespace Tests\Feature;

use Illuminate\Filesystem\Filesystem;
use Illuminate\Support\Facades\Artisan;
use Jaybizzle\MigrationsOrganiser\Commands\MigrateFlatten;
use Jaybizzle\MigrationsOrganiser\Commands\MigrateOrganise;
use Jaybizzle\MigrationsOrganiser\MigrationCreator;
use Jaybizzle\MigrationsOrganiser\Migrator;
use Tests\TestCase;

class MigrationsOrganiserServiceProviderTest extends TestCase
{
    private Filesystem $files;

    private string $tempDatabasePath;

    private string $migrationsPath;

    protected function setUp(): void
    {
        parent::setUp();

        $this->files = new Filesystem;
        $this->tempDatabasePath = sys_get_temp_dir().'/edulink-migrations-organiser-test-'.bin2hex(random_bytes(6));
        $this->migrationsPath = $this->tempDatabasePath.'/migrations';

        $this->files->ensureDirectoryExists($this->migrationsPath);

        // Point databasePath() at the temp directory so the organise/flatten
        // commands operate on fixtures instead of portal/database/migrations.
        $this->app->useDatabasePath($this->tempDatabasePath);
    }

    protected function tearDown(): void
    {
        if ($this->files->exists($this->tempDatabasePath)) {
            $this->files->deleteDirectory($this->tempDatabasePath);
        }

        parent::tearDown();
    }

    public function test_it_registers_organiser_migration_services(): void
    {
        $this->assertInstanceOf(MigrationCreator::class, app('migration.creator'));
        $this->assertInstanceOf(Migrator::class, app('migrator'));
    }

    public function test_it_registers_organise_and_flatten_commands(): void
    {
        $commands = Artisan::all();

        $this->assertInstanceOf(MigrateOrganise::class, $commands['migrate:organise'] ?? null);
        $this->assertInstanceOf(MigrateFlatten::class, $commands['migrate:flatten'] ?? null);
    }

    public function test_organise_command_moves_flat_migrations_into_year_month_folders(): void
    {
        $migration = $this->writeMigration('2024_01_15_000000_create_widgets_table.php');

        $this->artisan('migrate:organise')->assertExitCode(0);

        $this->assertFileDoesNotExist($migration);
        $this->assertFileExists($this->migrationsPath.'/2024/01/2024_01_15_000000_create_widgets_table.php');
    }

    public function test_flatten_command_moves_migrations_back_and_removes_date_directories(): void
    {
        $nestedMigration = $this->writeMigration('2024/01/2024_01_15_000000_create_widgets_table.php');

        $this->artisan('migrate:flatten', ['--force' => true])->assertExitCode(0);

        $this->assertFileDoesNotExist($nestedMigration);
        $this->assertFileExists($this->migrationsPath.'/2024_01_15_000000_create_widgets_table.php');
        $this->assertDirectoryDoesNotExist($this->migrationsPath.'/2024');
    }

    private function writeMigration(string $relativePath): string
    {
        $path = $this->migrationsPath.'/'.$relativePath;

        $this->files->ensureDirectoryExists(dirname($path));
        $this->files->put($path, "<?php\n\n// Test fixture.\n");

        return $path;
    }
}

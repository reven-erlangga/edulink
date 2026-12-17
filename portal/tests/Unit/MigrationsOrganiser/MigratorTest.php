<?php

namespace Tests\Unit\MigrationsOrganiser;

use Illuminate\Database\ConnectionResolverInterface;
use Illuminate\Database\Migrations\MigrationRepositoryInterface;
use Illuminate\Filesystem\Filesystem;
use Jaybizzle\MigrationsOrganiser\Migrator;
use Mockery;
use PHPUnit\Framework\TestCase;

class MigratorTest extends TestCase
{
    private Filesystem $files;

    private string $tempPath;

    protected function setUp(): void
    {
        parent::setUp();

        $this->files = new Filesystem;
        $this->tempPath = sys_get_temp_dir().'/edulink-migrator-test-'.bin2hex(random_bytes(6));

        $this->files->ensureDirectoryExists($this->tempPath);
    }

    protected function tearDown(): void
    {
        Mockery::close();

        if ($this->files->exists($this->tempPath)) {
            $this->files->deleteDirectory($this->tempPath);
        }

        parent::tearDown();
    }

    public function test_it_builds_year_month_folder_from_migration_timestamp(): void
    {
        $migrator = $this->makeMigrator();

        $this->assertSame(
            '2026/12/',
            $migrator->getDateFolderStructure('2026_12_18_000000_create_tenants_table')
        );
    }

    public function test_it_discovers_migrations_recursively_by_default(): void
    {
        $rootMigration = $this->writeMigration('2026_12_17_000000_create_root_table.php');
        $nestedMigration = $this->writeMigration('2026/12/2026_12_18_000000_create_nested_table.php');

        $migrations = $this->makeMigrator()->getMigrationFiles($this->tempPath);

        $this->assertEqualsCanonicalizing(
            [
                '2026_12_17_000000_create_root_table' => $rootMigration,
                '2026_12_18_000000_create_nested_table' => $nestedMigration,
            ],
            $migrations
        );
    }

    public function test_it_can_limit_discovery_to_the_base_folder(): void
    {
        $rootMigration = $this->writeMigration('2026_12_17_000000_create_root_table.php');
        $this->writeMigration('2026/12/2026_12_18_000000_create_nested_table.php');

        $migrations = $this->makeMigrator()->getMigrationFiles($this->tempPath, false);

        $this->assertSame(['2026_12_17_000000_create_root_table' => $rootMigration], $migrations);
    }

    public function test_it_expands_a_path_to_include_nested_directories(): void
    {
        $this->writeMigration('2026/12/2026_12_18_000000_create_nested_table.php');
        $this->files->ensureDirectoryExists($this->tempPath.'/archive');

        $folders = $this->makeMigrator()->getRecursiveFolders($this->tempPath);

        $this->assertContains($this->tempPath, $folders);
        $this->assertContains($this->tempPath.'/2026', $folders);
        $this->assertContains($this->tempPath.'/2026/12', $folders);
        $this->assertContains($this->tempPath.'/archive', $folders);
    }

    private function makeMigrator(): Migrator
    {
        // The repository and connection resolver are constructor
        // dependencies only; the methods under test never call them.
        return new Migrator(
            Mockery::mock(MigrationRepositoryInterface::class),
            Mockery::mock(ConnectionResolverInterface::class),
            $this->files
        );
    }

    private function writeMigration(string $relativePath): string
    {
        $path = $this->tempPath.'/'.$relativePath;

        $this->files->ensureDirectoryExists(dirname($path));
        $this->files->put($path, "<?php\n\n// Test fixture.\n");

        return $path;
    }
}

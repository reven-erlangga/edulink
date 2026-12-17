<?php

namespace Tests\Unit\MigrationsOrganiser;

use Carbon\Carbon;
use Carbon\CarbonImmutable;
use Illuminate\Container\Container;
use Illuminate\Filesystem\Filesystem;
use Illuminate\Support\DateFactory;
use Illuminate\Support\Facades\Facade;
use InvalidArgumentException;
use Jaybizzle\MigrationsOrganiser\MigrationCreator;
use PHPUnit\Framework\TestCase;

class MigrationCreatorTest extends TestCase
{
    private Filesystem $files;

    private string $tempPath;

    private Carbon $now;

    private MigrationCreator $creator;

    protected function setUp(): void
    {
        parent::setUp();

        $this->files = new Filesystem;
        $this->tempPath = sys_get_temp_dir().'/edulink-migration-creator-test-'.bin2hex(random_bytes(6));
        $this->files->ensureDirectoryExists($this->tempPath);

        $this->now = Carbon::now()->setTime(1, 2, 3);
        Carbon::setTestNow($this->now);
        CarbonImmutable::setTestNow($this->now->toImmutable());

        $container = new Container;
        $container->instance('date', new DateFactory);
        Facade::setFacadeApplication($container);
        Facade::clearResolvedInstances();

        $this->creator = new MigrationCreator($this->files, $this->tempPath.'/stubs');
    }

    protected function tearDown(): void
    {
        Carbon::setTestNow();
        CarbonImmutable::setTestNow();
        Facade::clearResolvedInstances();
        Facade::setFacadeApplication(null);

        if ($this->files->exists($this->tempPath)) {
            $this->files->deleteDirectory($this->tempPath);
        }

        parent::tearDown();
    }

    public function test_create_places_plain_migration_in_current_year_month_folder(): void
    {
        $path = $this->creator->create('create_organiser_widgets_table', $this->tempPath);

        $this->assertSame($this->expectedPath('create_organiser_widgets_table'), $path);
        $this->assertFileExists($path);
        $this->assertStringContainsString(
            'return new class extends Migration',
            $this->files->get($path)
        );
    }

    public function test_create_with_table_populates_stub_in_year_month_folder(): void
    {
        $path = $this->creator->create(
            'create_organiser_invoices_table',
            $this->tempPath,
            'organiser_invoices',
            true
        );

        $this->assertSame($this->expectedPath('create_organiser_invoices_table'), $path);
        $this->assertFileExists($path);
        $this->assertStringContainsString(
            "Schema::create('organiser_invoices'",
            $this->files->get($path)
        );
    }

    public function test_create_rejects_migration_when_named_class_already_exists_in_target_month(): void
    {
        $suffix = bin2hex(random_bytes(4));
        $name = 'create_organiser_widgets_'.$suffix.'_table';
        $class = 'CreateOrganiserWidgets'.ucfirst($suffix).'Table';
        $targetDirectory = $this->tempPath.'/'.$this->now->format('Y/m');

        $this->files->ensureDirectoryExists($targetDirectory);
        $this->files->put(
            $targetDirectory.'/'.$this->now->format('Y_m_d_His').'_'.$name.'.php',
            "<?php\n\nuse Illuminate\\Database\\Migrations\\Migration;\n\nclass {$class} extends Migration\n{\n    public function up(): void {}\n\n    public function down(): void {}\n}\n"
        );

        try {
            $this->creator->create($name, $this->tempPath);
            $this->fail('Expected InvalidArgumentException for duplicate migration class.');
        } catch (InvalidArgumentException $exception) {
            $this->assertStringContainsString("A {$class} class already exists.", $exception->getMessage());
        }

        $this->assertCount(1, $this->files->glob($targetDirectory.'/*.php'));
    }

    private function expectedPath(string $name): string
    {
        return $this->tempPath.'/'
            .$this->now->format('Y/m').'/'
            .$this->now->format('Y_m_d_His').'_'.$name.'.php';
    }
}

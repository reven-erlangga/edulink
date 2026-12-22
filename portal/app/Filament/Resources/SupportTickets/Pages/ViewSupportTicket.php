<?php

declare(strict_types=1);

namespace App\Filament\Resources\SupportTickets\Pages;

use App\Filament\Resources\SupportTickets\SupportTicketResource;
use App\Models\Platform\User;
use App\Models\Support\Ticket\Ticket;
use App\Models\Support\TicketAttachment\TicketAttachment;
use App\Models\Support\TicketMessage\TicketMessage;
use Bjanczak\FilamentFlexFields\Filament\Forms\Components\FlexTextInput;
use Bjanczak\FilamentFlexFields\Filament\Forms\Components\SelectField;
use Filament\Actions\Action;
use Filament\Forms\Components\ViewField;
use Filament\Notifications\Notification;
use Filament\Resources\Pages\ViewRecord;
use Filament\Schemas\Components\Group;
use Filament\Schemas\Components\Section;
use Filament\Schemas\Schema;
use Illuminate\Support\Carbon;
use Illuminate\Support\Facades\Auth;
use Illuminate\Support\Str;
use Livewire\WithFileUploads;

class ViewSupportTicket extends ViewRecord
{
    use WithFileUploads;

    protected static string $resource = SupportTicketResource::class;

    public string $replyMessage = '';

    public array $replyAttachments = [];

    public function mount(int|string $record): void
    {
        parent::mount($record);

        $this->refreshTicket();
    }

    public function form(Schema $schema): Schema
    {
        return $schema
            ->columns([
                'default' => 1,
                'lg' => 3,
            ])
            ->components([
                Group::make([
                    Section::make('Percakapan Tiket')
                        ->schema([
                            ViewField::make('conversation')
                                ->hiddenLabel()
                                ->view('filament.resources.support-tickets.components.chat-thread')
                                ->columnSpanFull(),
                        ]),
                ])->columnSpan(['lg' => 2]),

                Group::make([
                    Section::make('Informasi Tiket')
                        ->columns(2)
                        ->schema([
                            FlexTextInput::make('status')
                                ->label('Status')
                                ->formatStateUsing(fn ($state) => match ($state) {
                                    'open' => 'Terbuka (Open)',
                                    'in_progress' => 'Sedang Dikerjakan',
                                    'resolved' => 'Terselesaikan',
                                    'closed' => 'Ditutup',
                                    default => ucfirst((string) $state),
                                })
                                ->disabled()
                                ->columnSpan(1),

                            FlexTextInput::make('priority')
                                ->label('Prioritas')
                                ->formatStateUsing(fn ($state) => match ($state) {
                                    'urgent' => 'Mendesak (Urgent)',
                                    'high' => 'Tinggi',
                                    'normal' => 'Normal',
                                    'low' => 'Rendah',
                                    default => ucfirst((string) $state),
                                })
                                ->disabled()
                                ->columnSpan(1),

                            FlexTextInput::make('ticket_number')
                                ->label('No. Tiket')
                                ->disabled()
                                ->columnSpan(1),

                            FlexTextInput::make('category')
                                ->label('Kategori')
                                ->formatStateUsing(fn ($state) => match ($state) {
                                    'technical' => 'Teknis',
                                    'billing' => 'Tagihan',
                                    'account' => 'Akun',
                                    'feature_request' => 'Fitur Baru',
                                    default => ucfirst((string) $state),
                                })
                                ->disabled()
                                ->columnSpan(1),

                            FlexTextInput::make('tenant.name')
                                ->label('Yayasan / Klien')
                                ->placeholder('Umum / Non-Tenant')
                                ->disabled()
                                ->columnSpanFull(),

                            FlexTextInput::make('assignee.full_name')
                                ->label('Petugas Staf')
                                ->placeholder('Belum ditugaskan')
                                ->disabled()
                                ->columnSpanFull(),

                            FlexTextInput::make('created_at')
                                ->label('Waktu Masuk')
                                ->formatStateUsing(fn ($state) => filled($state) ? Carbon::parse($state)->format('d/m/Y H:i') : '-')
                                ->disabled()
                                ->columnSpan(1),

                            FlexTextInput::make('last_message_at')
                                ->label('Respon Terakhir')
                                ->formatStateUsing(fn ($state) => filled($state) ? Carbon::parse($state)->format('d/m/Y H:i') : 'Belum ada')
                                ->disabled()
                                ->columnSpan(1),
                        ]),
                ])->columnSpan(['lg' => 1]),
            ]);
    }

    protected function mutateFormDataBeforeFill(array $data): array
    {
        /** @var Ticket $ticket */
        $ticket = $this->getRecord();

        $data['tenant']['name'] = $ticket->tenant?->name ?? 'Umum / Non-Tenant';
        $data['assignee']['full_name'] = $ticket->assignee?->full_name ?? 'Belum ditugaskan';

        return $data;
    }

    public function refreshTicket(): void
    {
        $this->getRecord()->load([
            'tenant',
            'assignee',
            'messages' => fn ($query) => $query->orderBy('created_at', 'asc'),
            'messages.attachments',
        ]);
    }

    public function send(): void
    {
        /** @var Ticket $ticket */
        $ticket = $this->getRecord();

        if (in_array($ticket->status, [Ticket::STATUS_RESOLVED, Ticket::STATUS_CLOSED], true)) {
            Notification::make()
                ->title('Tiket ini sudah selesai/ditutup.')
                ->warning()
                ->send();

            return;
        }

        $this->validate([
            'replyMessage' => ['nullable', 'string', 'max:4000'],
            'replyAttachments' => ['array', 'max:10'],
            'replyAttachments.*' => ['file', 'max:20480'],
        ]);

        $message = trim((string) $this->replyMessage);
        $hasAttachments = is_array($this->replyAttachments) && count($this->replyAttachments) > 0;

        if ($message === '' && ! $hasAttachments) {
            Notification::make()
                ->title('Pesan atau lampiran tidak boleh kosong.')
                ->warning()
                ->send();

            return;
        }

        /** @var User|null $authUser */
        $authUser = Auth::user();

        $ticketMessage = TicketMessage::query()->create([
            'ticket_id' => $ticket->id,
            'sender_type' => $authUser ? get_class($authUser) : User::class,
            'sender_id' => $authUser ? $authUser->id : (string) Str::uuid(),
            'sender_name' => $authUser ? $authUser->full_name : 'Staf Platform',
            'body' => $message !== '' ? $message : 'Mengirim lampiran berkas.',
        ]);

        foreach ($this->replyAttachments as $file) {
            if (! is_object($file) || ! method_exists($file, 'storeAs')) {
                continue;
            }

            $originalName = trim((string) ($file->getClientOriginalName() ?? ''));
            $extension = trim((string) ($file->getClientOriginalExtension() ?? ''));

            $directory = 'ticket-attachments/'.$ticket->id;
            $fileNameForStorage = (string) Str::uuid().($extension !== '' ? '.'.$extension : '');

            $path = $file->storeAs($directory, $fileNameForStorage, 'public');

            TicketAttachment::query()->create([
                'message_id' => $ticketMessage->id,
                'file_path' => $path,
                'file_name' => $originalName ?: basename($path),
                'mime_type' => (string) ($file->getMimeType() ?? ''),
                'file_size' => (int) ($file->getSize() ?? 0),
            ]);
        }

        $ticket->forceFill([
            'last_message_at' => now(),
            'status' => $ticket->status === Ticket::STATUS_OPEN ? Ticket::STATUS_IN_PROGRESS : $ticket->status,
        ])->save();

        $this->replyMessage = '';
        $this->replyAttachments = [];

        $this->refreshTicket();

        Notification::make()
            ->title('Pesan balasan terkirim')
            ->success()
            ->send();
    }

    public function closeTicket(): void
    {
        /** @var Ticket $ticket */
        $ticket = $this->getRecord();

        $ticket->forceFill([
            'status' => Ticket::STATUS_CLOSED,
            'closed_at' => now(),
            'resolved_at' => now(),
        ])->save();

        $this->refreshTicket();

        Notification::make()
            ->title('Tiket berhasil ditutup')
            ->success()
            ->send();
    }

    public function reopenTicket(): void
    {
        /** @var Ticket $ticket */
        $ticket = $this->getRecord();

        $ticket->forceFill([
            'status' => Ticket::STATUS_IN_PROGRESS,
            'closed_at' => null,
            'resolved_at' => null,
        ])->save();

        $this->refreshTicket();

        Notification::make()
            ->title('Tiket dibuka kembali')
            ->info()
            ->send();
    }

    public function updateAssignee(?string $assigneeId): void
    {
        /** @var Ticket $ticket */
        $ticket = $this->getRecord();

        $ticket->update(['assigned_to' => filled($assigneeId) ? $assigneeId : null]);
        $this->refreshTicket();

        Notification::make()
            ->title('Petugas berhasil diperbarui')
            ->success()
            ->send();
    }

    protected function getHeaderActions(): array
    {
        /** @var Ticket $ticket */
        $ticket = $this->getRecord();

        $isClosed = in_array($ticket->status, [Ticket::STATUS_RESOLVED, Ticket::STATUS_CLOSED], true);

        return [
            Action::make('assignModal')
                ->label('Tugaskan Staf')
                ->icon('heroicon-o-user-plus')
                ->color('gray')
                ->form([
                    SelectField::make('assigned_to')
                        ->label('Pilih Petugas Staf')
                        ->options(fn () => User::pluck('full_name', 'id')->toArray())
                        ->default($ticket->assigned_to)
                        ->searchable()
                        ->required(),
                ])
                ->action(fn (array $data) => $this->updateAssignee($data['assigned_to'])),

            $isClosed
                ? Action::make('reopen')
                    ->label('Buka Kembali Tiket')
                    ->icon('heroicon-o-arrow-path')
                    ->color('warning')
                    ->action(fn () => $this->reopenTicket())
                : Action::make('close')
                    ->label('Tandai Selesai & Tutup')
                    ->icon('heroicon-o-check-badge')
                    ->color('success')
                    ->requiresConfirmation()
                    ->action(fn () => $this->closeTicket()),
        ];
    }
}

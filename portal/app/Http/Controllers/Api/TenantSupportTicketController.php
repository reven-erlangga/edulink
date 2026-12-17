<?php

declare(strict_types=1);

namespace App\Http\Controllers\Api;

use App\Http\Controllers\Controller;
use App\Models\Support\Ticket\Ticket;
use App\Models\Support\TicketAttachment\TicketAttachment;
use App\Models\Support\TicketMessage\TicketMessage;
use App\Models\Tenancy\Tenant\Tenant;
use Illuminate\Http\JsonResponse;
use Illuminate\Http\Request;
use Illuminate\Support\Str;

class TenantSupportTicketController extends Controller
{
    /**
     * Endpoint bagi Klien/Tenant (Yayasan/Sekolah) untuk membuat tiket kendala baru.
     */
    public function store(Request $request): JsonResponse
    {
        $validated = $request->validate([
            'tenant_id' => ['required', 'uuid', 'exists:tenants,id'],
            'subject' => ['required', 'string', 'max:255'],
            'description' => ['required', 'string', 'max:5000'],
            'category' => ['nullable', 'string', 'in:technical,billing,account,feature_request'],
            'priority' => ['nullable', 'string', 'in:low,normal,high,urgent'],
            'attachments' => ['nullable', 'array', 'max:5'],
            'attachments.*' => ['file', 'max:10240'],
        ]);

        $tenant = Tenant::findOrFail($validated['tenant_id']);

        $ticket = Ticket::query()->create([
            'ticket_number' => 'TCK-' . date('Ym') . '-' . str_pad((string) rand(100, 999), 3, '0', STR_PAD_LEFT),
            'tenant_id' => $tenant->id,
            'subject' => $validated['subject'],
            'description' => $validated['description'],
            'category' => $validated['category'] ?? Ticket::CATEGORY_TECHNICAL,
            'priority' => $validated['priority'] ?? Ticket::PRIORITY_NORMAL,
            'status' => Ticket::STATUS_OPEN,
            'last_message_at' => now(),
        ]);

        // Buat pesan pertama dari tenant
        $message = TicketMessage::query()->create([
            'ticket_id' => $ticket->id,
            'sender_type' => Tenant::class,
            'sender_id' => $tenant->id,
            'sender_name' => $tenant->name,
            'body' => $validated['description'],
        ]);

        // Simpan lampiran berkas jika ada
        if ($request->hasFile('attachments')) {
            foreach ($request->file('attachments') as $file) {
                $originalName = trim((string) ($file->getClientOriginalName() ?? ''));
                $extension = trim((string) ($file->getClientOriginalExtension() ?? ''));
                $directory = 'ticket-attachments/' . $ticket->id;
                $fileNameForStorage = (string) Str::uuid() . ($extension !== '' ? '.' . $extension : '');
                $path = $file->storeAs($directory, $fileNameForStorage, 'public');

                TicketAttachment::query()->create([
                    'message_id' => $message->id,
                    'file_path' => $path,
                    'file_name' => $originalName ?: basename($path),
                    'mime_type' => (string) ($file->getMimeType() ?? ''),
                    'file_size' => (int) ($file->getSize() ?? 0),
                ]);
            }
        }

        return response()->json([
            'success' => true,
            'message' => 'Tiket bantuan berhasil diajukan.',
            'data' => [
                'ticket_id' => $ticket->id,
                'ticket_number' => $ticket->ticket_number,
                'status' => $ticket->status,
            ],
        ], 201);
    }

    /**
     * Endpoint bagi Klien/Tenant untuk membalas percakapan pada tiket.
     */
    public function reply(Request $request, Ticket $ticket): JsonResponse
    {
        $validated = $request->validate([
            'body' => ['required', 'string', 'max:4000'],
            'attachments' => ['nullable', 'array', 'max:5'],
            'attachments.*' => ['file', 'max:10240'],
        ]);

        if (in_array($ticket->status, [Ticket::STATUS_RESOLVED, Ticket::STATUS_CLOSED], true)) {
            return response()->json([
                'success' => false,
                'message' => 'Tiket ini telah ditutup.',
            ], 422);
        }

        $tenant = $ticket->tenant;

        $message = TicketMessage::query()->create([
            'ticket_id' => $ticket->id,
            'sender_type' => Tenant::class,
            'sender_id' => $tenant ? $tenant->id : (string) Str::uuid(),
            'sender_name' => $tenant ? $tenant->name : 'Klien Yayasan',
            'body' => $validated['body'],
        ]);

        if ($request->hasFile('attachments')) {
            foreach ($request->file('attachments') as $file) {
                $originalName = trim((string) ($file->getClientOriginalName() ?? ''));
                $extension = trim((string) ($file->getClientOriginalExtension() ?? ''));
                $directory = 'ticket-attachments/' . $ticket->id;
                $fileNameForStorage = (string) Str::uuid() . ($extension !== '' ? '.' . $extension : '');
                $path = $file->storeAs($directory, $fileNameForStorage, 'public');

                TicketAttachment::query()->create([
                    'message_id' => $message->id,
                    'file_path' => $path,
                    'file_name' => $originalName ?: basename($path),
                    'mime_type' => (string) ($file->getMimeType() ?? ''),
                    'file_size' => (int) ($file->getSize() ?? 0),
                ]);
            }
        }

        $ticket->forceFill([
            'last_message_at' => now(),
            'status' => Ticket::STATUS_OPEN, // Kembali terbuka saat klien membalas
        ])->save();

        return response()->json([
            'success' => true,
            'message' => 'Balasan berhasil dikirim.',
            'data' => [
                'message_id' => $message->id,
            ],
        ]);
    }
}

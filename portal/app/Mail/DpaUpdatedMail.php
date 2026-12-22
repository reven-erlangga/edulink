<?php

namespace App\Mail;

use Illuminate\Bus\Queueable;
use Illuminate\Mail\Mailable;
use Illuminate\Mail\Mailables\Content;
use Illuminate\Mail\Mailables\Envelope;

class DpaUpdatedMail extends Mailable
{
    use Queueable;

    public function __construct(
        public string $version,
        public string $title,
        public string $legalUrl,
    ) {}

    public function envelope(): Envelope
    {
        return new Envelope(
            subject: "DPA EduLink Versi {$this->version} Berlaku — Perlu Persetujuan Ulang",
        );
    }

    public function content(): Content
    {
        return new Content(
            htmlString: '<p>Halo,</p>'
                ."<p><strong>{$this->title}</strong> kini berlaku dan menggantikan versi sebelumnya. "
                .'Mohon baca perubahannya lalu berikan persetujuan ulang melalui Pengaturan Yayasan di aplikasi EduLink:</p>'
                ."<p><a href='{$this->legalUrl}'>{$this->legalUrl}</a></p>"
                .'<p>Persetujuan Anda tercatat elektronik beserta versi dan waktu penerimaannya.</p>'
                .'<p>— Tim EduLink</p>',
        );
    }
}

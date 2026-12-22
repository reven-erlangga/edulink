<?php

namespace App\Mail;

use Illuminate\Bus\Queueable;
use Illuminate\Mail\Mailable;
use Illuminate\Mail\Mailables\Content;
use Illuminate\Mail\Mailables\Envelope;

class SchoolInvitationMail extends Mailable
{
    use Queueable;

    public function __construct(
        public string $schoolName,
        public string $activationUrl,
        public string $expiresText,
    ) {}

    public function envelope(): Envelope
    {
        return new Envelope(
            subject: "Undangan Aktivasi Admin {$this->schoolName} — EduLink",
        );
    }

    public function content(): Content
    {
        return new Content(
            htmlString: '<p>Halo,</p>'
                ."<p>Akun admin sekolah <strong>{$this->schoolName}</strong> di EduLink telah disiapkan. "
                .'Klik tautan berikut untuk mengaktifkan akun, melengkapi nama sekolah dan logo, lalu membuat kata sandi:</p>'
                ."<p><a href='{$this->activationUrl}'>{$this->activationUrl}</a></p>"
                ."<p>Tautan berlaku {$this->expiresText}. Jika sudah kedaluwarsa, minta operator portal "
                .'mengirim ulang undangan.</p>'
                .'<p>— Tim EduLink</p>',
        );
    }
}

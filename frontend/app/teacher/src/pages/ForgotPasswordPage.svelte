<script lang="ts">
  import ForgotPasswordFlow from '@edulink/mobile-core/ui/organisms/forgot-password/ForgotPasswordFlow.svelte';
  import { CLIENT_URL, CONFIG } from '../lib/config';
  import { t } from '../lib/i18n.svelte';
</script>

<ForgotPasswordFlow {t} clientUrl={CLIENT_URL} tenant={CONFIG.tenant} />

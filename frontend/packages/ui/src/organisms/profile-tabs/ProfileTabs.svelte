<!--
  COMPONENT · ProfileTabs (Svelte 5 Runes)
  Tab profil: Account | Permission | School | Student.
  Data serializable dari frontmatter .astro; form akun POST zero-JS ke API.
-->
<script lang="ts">
  import type { ProfileTabsStrings } from './profile-tabs.types';
  import Avatar from '@edulink/ui/atoms/avatar/Avatar.svelte';
  import Button from '@edulink/ui/atoms/button/Button.svelte';
  import TabBar from '@edulink/ui/molecules/tab-bar/TabBar.svelte';
  import TextField from '@edulink/ui/molecules/text-field/TextField.svelte';
  import ImageUpload from '@edulink/ui/molecules/image-upload/ImageUpload.svelte';

  interface PermissionGroupItem {
    code: string;
    label: string;
  }
  interface PermissionGroup {
    resource: string;
    label: string;
    codes: PermissionGroupItem[];
  }
  interface SchoolItem {
    id: string;
    name: string;
    code: string;
  }
  interface StudentItem {
    id: string;
    nis: string;
    fullName: string;
  }
  interface Props {
    initialTab: string;
    profileName: string;
    fullName: string;
    email: string;
    phone: string | null;
    photoUrl: string | null;
    userId: string;
    roleLabels: string;
    ok: boolean;
    errorMessage?: string | undefined;
    permissionGroups: PermissionGroup[];
    permissionCount: number;
    schools: SchoolItem[] | null;
    students: StudentItem[] | null;
    /** Bahasa UI komponen ('id' default — seluruh label dari kamus ini). */
    /** Label UI dari pemanggil (kamus i18n app). */
    strings: ProfileTabsStrings;
  }

  let {
    initialTab,
    profileName,
    fullName,
    email,
    phone,
    photoUrl,
    userId,
    roleLabels,
    ok,
    errorMessage,
    permissionGroups,
    permissionCount,
    schools,
    students,
    strings: STR,
  }: Props = $props();

  const tabItems = $derived([
    { value: 'account', label: STR.tabAccount },
    { value: 'permission', label: STR.tabPermission, count: permissionCount },
    ...(schools !== null ? [{ value: 'school', label: STR.tabSchool, count: schools.length }] : []),
    ...(students !== null ? [{ value: 'student', label: STR.tabStudent, count: students.length }] : []),
  ]);

  let activeTab = $state(tabItems.some((i) => i.value === initialTab) ? initialTab : 'account');

  function handleChange(value: string) {
    activeTab = value;
    if (typeof window !== 'undefined') {
      window.history.replaceState(null, '', `${window.location.pathname}?tab=${value}`);
    }
  }


</script>

<div class="mt-4">
  <TabBar items={tabItems} value={activeTab} onChange={handleChange} label={STR.profileTabLabel} />
</div>

{#if activeTab === 'account'}
  <div role="tabpanel" aria-label={STR.accountAriaLabel}>
    <section class="mt-4 rounded-xl border border-neutral-200 bg-neutral-0 p-6">
      <div class="flex flex-wrap items-start gap-5">
        <Avatar name={profileName} src={photoUrl ?? undefined} size="xl" />
        <div class="min-w-0 flex-1">
          <h2 class="text-base font-semibold text-neutral-900">{STR.accountTitle}</h2>
          <p class="mt-1 text-sm text-neutral-500">
            {STR.accountDesc}
          </p>
          {#if ok}
            <p role="status" class="mt-2 text-sm text-emerald-600 dark:text-emerald-400">{STR.saved}</p>
          {/if}
          {#if errorMessage}
            <p role="alert" class="mt-2 text-sm text-danger-600 dark:text-danger-400">{errorMessage}</p>
          {/if}
          <form method="POST" action="/api/settings/profile" class="mt-4 grid gap-4 sm:grid-cols-2">
            <TextField label={STR.fieldFullName} name="fullName" type="text" autocomplete="name" required value={fullName} />
            <TextField
              label={STR.fieldEmail}
              type="email"
              autocomplete="email"
              readonly
              value={email}
              hint={STR.emailHint}
              inputClass="bg-neutral-50 text-neutral-500"
            />
            <TextField label={STR.fieldPhone} name="phone" type="tel" autocomplete="tel" value={phone ?? ''} placeholder="0812…" />
            <ImageUpload
              name="photoUrl"
              value={photoUrl}
              uploadUrl="/api/settings/avatar"
              label={STR.fieldPhotoUrl}
              strings={{
                change: STR.changePhoto,
                hint: STR.photoHint,
                uploading: STR.photoUploading,
                invalid: STR.photoInvalid,
                tooBig: STR.photoTooBig,
                failed: STR.photoFailed,
              }}
            />
            <div class="flex justify-end sm:col-span-2">
              <Button type="submit">{STR.saveChanges}</Button>
            </div>
          </form>
        </div>
      </div>

      <dl class="mt-5 grid grid-cols-1 gap-4 border-t border-neutral-100 pt-5 sm:grid-cols-2">
        <div class="rounded-md bg-neutral-50 p-3">
          <dt class="text-xs text-neutral-500">{STR.userIdLabel}</dt>
          <dd class="text-sm text-neutral-900 break-all">{userId}</dd>
        </div>
        <div class="rounded-md bg-neutral-50 p-3">
          <dt class="text-xs text-neutral-500">{STR.roleLabel}</dt>
          <dd class="text-sm text-neutral-900">{roleLabels || '-'}</dd>
        </div>
      </dl>
    </section>

    <div class="mt-6 flex flex-wrap items-center gap-3">
      <form method="POST" action="/api/auth/logout">
        <Button type="submit" variant="outline">{STR.logout}</Button>
      </form>
      <Button href="/settings/profile/devices" variant="outline">{STR.devices}</Button>
      <Button href="/settings/profile/change-password" variant="outline">{STR.changePassword}</Button>
    </div>
  </div>
{:else if activeTab === 'permission'}
  <div role="tabpanel" aria-label={STR.permissionAriaLabel}>
    <section class="mt-4 rounded-xl border border-neutral-200 bg-neutral-0 p-6">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <h2 class="text-base font-semibold text-neutral-900">{STR.permissionsTitle}</h2>
        <span class="rounded-full bg-brand-50 px-2.5 py-0.5 text-xs font-medium text-brand-700 dark:bg-brand-900/40 dark:text-brand-200">
          {permissionCount} {STR.permissionsSuffix}
        </span>
      </div>
      {#if permissionCount === 0}
        <p class="mt-2 text-sm text-neutral-500">{STR.noPermissions}</p>
      {:else}
        <p class="mt-1 text-xs text-neutral-500">
          {STR.permissionsHint}
        </p>
        {#each permissionGroups as group (group.resource)}
          <div class="mt-4">
            <h3 class="flex flex-wrap items-baseline gap-x-2 text-xs font-semibold tracking-wide text-neutral-700 uppercase">
              {group.label}
              <span class="font-mono text-2xs font-normal text-neutral-400 normal-case">{group.resource}</span>
              <span class="text-2xs font-normal text-neutral-400">· {group.codes.length} {STR.permissionsSuffix}</span>
            </h3>
            <div class="mt-2 flex flex-wrap gap-1.5">
              {#each group.codes as item (item.code)}
                <span
                  title={item.code}
                  class="cursor-default rounded-full border border-neutral-200 bg-neutral-50 px-2.5 py-1 text-xs text-neutral-700"
                >
                  {item.label}
                </span>
              {/each}
            </div>
          </div>
        {/each}
      {/if}
    </section>
  </div>
{:else if activeTab === 'school' && schools !== null}
  <div role="tabpanel" aria-label={STR.schoolAriaLabel}>
    <section class="mt-4">
      <h2 class="mb-2 text-lg font-semibold text-neutral-900">{STR.schoolTitle}</h2>
      {#if schools.length === 0}
        <p class="text-sm text-neutral-500">{STR.noSchools}</p>
      {:else}
        <ul class="grid gap-3 sm:grid-cols-2">
          {#each schools as sc (sc.id)}
            <li class="rounded-xl border border-neutral-200 bg-neutral-0 p-4">
              <p class="font-medium text-neutral-900">{sc.name}</p>
              <p class="text-sm text-neutral-500">{STR.codeLabel} {sc.code}</p>
            </li>
          {/each}
        </ul>
      {/if}
    </section>
  </div>
{:else if activeTab === 'student' && students !== null}
  <div role="tabpanel" aria-label={STR.studentAriaLabel}>
    <section class="mt-4">
      <h2 class="mb-2 text-lg font-semibold text-neutral-900">{STR.studentsTitle}</h2>
      {#if students.length === 0}
        <p class="text-sm text-neutral-500">{STR.noStudents}</p>
      {:else}
        <div class="overflow-hidden rounded-xl border border-neutral-200 bg-neutral-0">
          <table class="w-full text-sm">
            <thead class="bg-neutral-50 text-left">
              <tr>
                <th class="px-3 py-2 font-semibold text-neutral-900">{STR.nisLabel}</th>
                <th class="px-3 py-2 font-semibold text-neutral-900">{STR.nameLabel}</th>
              </tr>
            </thead>
            <tbody>
              {#each students as st (st.id)}
                <tr class="border-t border-neutral-200">
                  <td class="px-3 py-2 text-neutral-700">{st.nis}</td>
                  <td class="px-3 py-2 text-neutral-700">{st.fullName}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      {/if}
    </section>
  </div>
{/if}

// casman - Universal Man Page Viewer

(function() {
    'use strict';

    const appConfig = document.currentScript;
    const appBasePath = appConfig ? appConfig.dataset.baseurl || '/' : '/';

    // Initialize when DOM is ready
    let frontendMessages = {};
    let englishFrontendMessages = {};
    const toastIcons = { success: '✓', error: '✗', warning: '⚠', info: 'ℹ' };
    const toastQueue = [];
    const activeToasts = new Map();
    let nextToastID = 1;
    const THEMES = ['dark', 'light', 'auto'];
    const submitButtonStates = new WeakMap();

    function nextTheme(current) {
        return THEMES[(THEMES.indexOf(current) + 1) % THEMES.length];
    }

    function setSubmitBusy(form, busy) {
        Array.from(form.elements).filter(function(element) {
            return element.type === 'submit';
        }).forEach(function(button) {
            if (busy) {
                if (submitButtonStates.has(button)) return;
                const state = {
                    html: button.tagName === 'BUTTON' ? button.innerHTML : '',
                    value: button.value,
                    minWidth: button.style.minWidth,
                    ariaBusy: button.getAttribute('aria-busy'),
                    ariaDisabled: button.getAttribute('aria-disabled'),
                    ariaLabel: button.getAttribute('aria-label'),
                    loadingLabel: null
                };
                submitButtonStates.set(button, state);
                button.style.minWidth = button.offsetWidth + 'px';
                button.setAttribute('aria-busy', 'true');
                button.setAttribute('aria-disabled', 'true');
                const loadingText = button.dataset.loadingText || (appConfig && appConfig.dataset.loadingText) || '';
                if (loadingText) {
                    if (button.tagName === 'INPUT') {
                        button.setAttribute('aria-label', loadingText);
                        const label = document.createElement('span');
                        label.className = 'text-muted';
                        label.setAttribute('role', 'status');
                        label.textContent = loadingText;
                        button.insertAdjacentElement('afterend', label);
                        state.loadingLabel = label;
                    } else {
                        button.textContent = loadingText;
                    }
                }
                return;
            }
            const state = submitButtonStates.get(button);
            if (!state) return;
            if (state.loadingLabel) state.loadingLabel.remove();
            if (button.tagName === 'INPUT') button.value = state.value;
            else button.innerHTML = state.html;
            button.style.minWidth = state.minWidth;
            if (state.ariaBusy === null) button.removeAttribute('aria-busy');
            else button.setAttribute('aria-busy', state.ariaBusy);
            if (state.ariaDisabled === null) button.removeAttribute('aria-disabled');
            else button.setAttribute('aria-disabled', state.ariaDisabled);
            if (state.ariaLabel === null) button.removeAttribute('aria-label');
            else button.setAttribute('aria-label', state.ariaLabel);
            submitButtonStates.delete(button);
        });
        if (busy) form.dataset.submitting = 'true';
        else delete form.dataset.submitting;
    }

    function prepareSubmitRetry(form, response) {
        const input = form.elements.namedItem('submit_id');
        const replacement = response && response.headers.get('X-Submit-ID');
        if (input instanceof HTMLInputElement && replacement) input.value = replacement;
        setSubmitBusy(form, false);
    }

    document.addEventListener('submit', function(event) {
        const form = event.target;
        if (!(form instanceof HTMLFormElement) || form.method === 'dialog') return;
        if (form.dataset.submitting) {
            event.preventDefault();
            event.stopImmediatePropagation();
            return;
        }
        setSubmitBusy(form, true);
    }, true);

    window.addEventListener('pageshow', function(event) {
        if (event.persisted) {
            document.querySelectorAll('form[data-submitting]').forEach(function(form) {
                setSubmitBusy(form, false);
            });
        }
    });

    function appPath(value) {
        const prefix = appBasePath;
        if (prefix === '/' || !value.startsWith('/') || value.startsWith('//')) return value;
        const base = prefix.replace(/\/+$/, '');
        if (value === base || value.startsWith(base + '/')) return value;
        return base + value;
    }

    initBookmarkManager(true);
    initInstallPrompt();

    document.addEventListener('DOMContentLoaded', function() {
        const lang = document.documentElement.lang || 'en';
        Promise.all([
            fetch(appPath('/locales/' + encodeURIComponent(lang) + '.json')).then(response => response.json()),
            lang === 'en' ? Promise.resolve(null) : fetch(appPath('/locales/en.json')).then(response => response.json())
        ]).then(function(documents) {
            frontendMessages = documents[0].frontend || {};
            englishFrontendMessages = documents[1] ? documents[1].frontend || {} : frontendMessages;
            init();
        }).catch(function() {
            fetch(appPath('/locales/en.json')).then(response => response.json()).then(function(document) {
                frontendMessages = document.frontend || {};
                englishFrontendMessages = frontendMessages;
                init();
            }).catch(init);
        });
    });

    function tr(key, values) {
        let message = frontendMessages[key] || englishFrontendMessages[key] || key;
        Object.keys(values || {}).forEach(name => {
            message = message.split('{' + name + '}').join(String(values[name]));
        });
        return message;
    }

    function trHTML(key, values) {
        return escapeHTML(tr(key, values));
    }

    function init() {
        initSearch();
        initBookmarks();
        initBookmarkManager();
        initHistory();
        initKeyboardShortcuts();
        initToC();
        initCopyButtons();
        initGalleryModals();
        initSeeAlsoPreview();
        initCompareDiff();
        initBookmarkTags();
        initToastFlash();
        initI18nStaleWarning();
        initSwipe();
        initOfflineStrings();
        initServiceWorker();
        initConsent();
        initAnnouncements();
        initThemeToggle();
        initPrintButton();
        initHealthRefresh();
    }

    function initThemeToggle() {
        document.querySelectorAll('.theme-toggle-form').forEach(function(form) {
            form.addEventListener('submit', async function(event) {
                event.preventDefault();
                const live = (document.documentElement.className.match(/\btheme-(dark|light|auto)\b/) || [])[1] || 'dark';
                const next = nextTheme(live);
                form.elements.theme.value = next;
                try {
                    const response = await fetch(form.action, {
                        method: 'POST',
                        body: new URLSearchParams(new FormData(form)),
                        credentials: 'same-origin',
                        headers: { 'X-CSRF-Token': form.elements.csrf_token.value }
                    });
                    if (!response.ok) {
                    prepareSubmitRetry(form, response);
                    return;
                    }
                    document.documentElement.classList.remove(...THEMES.map(function(theme) { return 'theme-' + theme; }));
                    document.documentElement.classList.add('theme-' + next);
                    form.elements.theme.value = nextTheme(next);
                    setSubmitBusy(form, false);
                } catch (_error) {
                    prepareSubmitRetry(form);
                }
            });
        });
    }

    function initAnnouncements() {
        document.querySelectorAll('.site-banner .site-banner-dismiss').forEach(function(form) {
            form.addEventListener('submit', function(event) {
                event.preventDefault();
                fetch(form.action, {
                    method: 'POST',
                    body: new URLSearchParams(new FormData(form)),
                    credentials: 'same-origin',
                    headers: { 'Accept': 'text/html' }
                }).then(function(response) {
                    if (!response.ok) {
                        prepareSubmitRetry(form, response);
                        return;
                    }
                    const banner = form.closest('.site-banner');
                    if (banner) banner.remove();
                }).catch(function() {
                    prepareSubmitRetry(form);
                });
            });
        });
    }

    function initOfflineStrings() {
        if (!('caches' in window) || !document.body) return;
        const strings = {
            lang: appConfig ? appConfig.dataset.offlineLang || 'en' : 'en',
            dir: appConfig ? appConfig.dataset.offlineDirection || 'ltr' : 'ltr',
            title: appConfig ? appConfig.dataset.offlineTitle || '' : '',
            heading: appConfig ? appConfig.dataset.offlineHeading || '' : '',
            message: appConfig ? appConfig.dataset.offlineMessage || '' : '',
            unavailable_title: appConfig ? appConfig.dataset.offlineUnavailableTitle || '' : '',
            unavailable_heading: appConfig ? appConfig.dataset.offlineUnavailableHeading || '' : '',
            unavailable_message: appConfig ? appConfig.dataset.offlineUnavailableMessage || '' : '',
            reload: appConfig ? appConfig.dataset.offlineReload || '' : ''
        };
        const appName = appConfig ? appConfig.dataset.offlineApp || 'casman' : 'casman';
        caches.open(appName + '-offline-strings').then(function(cache) {
            return cache.put(appPath('/offline-strings.json'), new Response(JSON.stringify(strings), {
                headers: { 'Content-Type': 'application/json' }
            }));
        }).catch(function() {});
    }

    function initToastFlash() {
        const flash = document.querySelector('[data-js-toast-flash]');
        if (flash) showToast(flash.textContent, flash.dataset.jsToastFlash || 'info');
    }

    function toastDurations() {
        const data = (document.getElementById('toast-container') || {}).dataset || {};
        function seconds(value, fallback) {
            const parsed = Number.parseFloat(value);
            return Number.isFinite(parsed) && parsed >= 0 ? parsed * 1000 : fallback * 1000;
        }
        return {
            success: seconds(data.toastDuration, 3),
            info: seconds(data.toastDuration, 3),
            warning: seconds(data.toastWarningDuration, 5),
            error: 0
        };
    }

    function showToast(message, type) {
        const container = document.getElementById('toast-container');
        if (!container) return '';
        const toastType = Object.prototype.hasOwnProperty.call(toastIcons, type) ? type : 'info';
        const toastID = String(nextToastID++);
        const duration = toastDurations()[toastType];
        toastQueue.push({ id: toastID, message: String(message), type: toastType, duration: duration });
        displayQueuedToasts();
        return toastID;
    }

    function displayQueuedToasts() {
        const container = document.getElementById('toast-container');
        while (container && activeToasts.size < 5 && toastQueue.length) {
            const item = toastQueue.shift();
            const toast = document.createElement('div');
            toast.className = 'toast toast-' + item.type;
            toast.dataset.toastId = item.id;
            toast.setAttribute('role', 'alert');
            toast.setAttribute('aria-live', 'polite');
            const icon = document.createElement('span');
            icon.className = 'toast-icon';
            icon.setAttribute('aria-hidden', 'true');
            icon.textContent = toastIcons[item.type];
            const text = document.createElement('span');
            text.className = 'toast-message';
            text.textContent = item.message;
            const close = document.createElement('button');
            close.className = 'toast-close';
            close.type = 'button';
            close.setAttribute('aria-label', tr('server_ui.dismiss', {}));
            close.textContent = '×';
            const state = { element: toast, timer: 0, started: 0, remaining: item.duration };
            activeToasts.set(item.id, state);
            close.addEventListener('click', function(event) { event.stopPropagation(); dismissToast(item.id); });
            toast.addEventListener('click', function() { dismissToast(item.id); });
            toast.addEventListener('mouseenter', function() { pauseToast(item.id); });
            toast.addEventListener('mouseleave', function() { resumeToast(item.id); });
            toast.append(icon, text, close);
            if (item.duration > 0) {
                const progress = document.createElement('span');
                progress.className = 'toast-progress';
                progress.setAttribute('aria-hidden', 'true');
                toast.append(progress);
            }
            container.prepend(toast);
            requestAnimationFrame(function() { toast.classList.add('toast-visible'); });
            resumeToast(item.id);
        }
    }

    function pauseToast(id) {
        const state = activeToasts.get(String(id));
        if (!state || !state.timer) return;
        window.clearTimeout(state.timer);
        state.timer = 0;
        state.remaining = Math.max(0, state.remaining - (performance.now() - state.started));
    }

    function resumeToast(id) {
        const state = activeToasts.get(String(id));
        if (!state || state.timer || state.remaining <= 0) return;
        state.started = performance.now();
        state.timer = window.setTimeout(function() { dismissToast(id); }, state.remaining);
    }

    function dismissToast(id) {
        const key = String(id);
        const state = activeToasts.get(key);
        if (!state || state.closing) return;
        state.closing = true;
        window.clearTimeout(state.timer);
        state.element.classList.remove('toast-visible');
        state.element.classList.add('toast-removing');
        window.setTimeout(function() {
            state.element.remove();
            activeToasts.delete(key);
            displayQueuedToasts();
        }, 250);
    }

    function dismissAllToasts() {
        Array.from(activeToasts.keys()).forEach(dismissToast);
        toastQueue.length = 0;
    }

    window.showToast = showToast;
    window.dismissToast = dismissToast;
    window.dismissAllToasts = dismissAllToasts;
    document.addEventListener('keydown', function(event) {
        if (event.key === 'Escape') {
            const topToast = document.querySelector('#toast-container .toast');
            if (topToast) dismissToast(topToast.dataset.toastId);
        }
    });

    function initServiceWorker() {
        if (!('serviceWorker' in navigator)) return;
        const banner = document.querySelector('[data-js-update-available]');
        const updateButton = document.querySelector('[data-js-update-now]');
        let updateAccepted = false;
        let reloading = false;
        let reloadTimer = 0;

        function publishOfflineVariant(worker) {
            const meta = document.querySelector('meta[name="offline-variant"]');
            const variant = meta && meta.content;
            if (worker && variant) worker.postMessage({ type: 'OFFLINE_VARIANT', variant: variant });
        }

        function publishNetworkState(worker) {
            if (worker) worker.postMessage({ type: 'NETWORK_STATE', online: navigator.onLine !== false });
        }

        window.addEventListener('online', function() { publishNetworkState(navigator.serviceWorker.controller); });
        window.addEventListener('offline', function() { publishNetworkState(navigator.serviceWorker.controller); });
        publishNetworkState(navigator.serviceWorker.controller);

        navigator.serviceWorker.addEventListener('controllerchange', function() {
            const worker = navigator.serviceWorker.controller;
            publishOfflineVariant(worker);
            publishNetworkState(worker);
            if (!updateAccepted || reloading) return;
            reloading = true;
            window.clearTimeout(reloadTimer);
            window.location.reload();
        });

        navigator.serviceWorker.register(appPath('/service-worker.js'), { scope: appBasePath }).then(function(registration) {
            const worker = navigator.serviceWorker.controller || registration.active;
            publishOfflineVariant(worker);
            publishNetworkState(worker);
            function showUpdate() {
                if (registration.waiting && navigator.serviceWorker.controller && banner) banner.hidden = false;
            }
            showUpdate();
            registration.addEventListener('updatefound', function() {
                const worker = registration.installing;
                if (!worker) return;
                worker.addEventListener('statechange', function() {
                    if (worker.state === 'installed') showUpdate();
                });
            });
            if (updateButton) updateButton.addEventListener('click', function() {
                const waiting = registration.waiting;
                if (!waiting) {
                    registration.update().catch(function() {});
                    return;
                }
                updateAccepted = true;
                waiting.postMessage({ type: 'SKIP_WAITING' });
                reloadTimer = window.setTimeout(function() {
                    if (reloading) return;
                    reloading = true;
                    window.location.reload();
                }, 5000);
            });
        }).catch(function() {});
    }

    function initInstallPrompt() {
        const button = document.querySelector('[data-install-action]');
        if (!button) return;

        let deferredPrompt = null;
        window.addEventListener('beforeinstallprompt', function(event) {
            event.preventDefault();
            deferredPrompt = event;
            button.hidden = false;
        });

        button.addEventListener('click', function() {
            if (!deferredPrompt) return;
            const prompt = deferredPrompt;
            deferredPrompt = null;
            button.disabled = true;
            Promise.resolve().then(function() {
                return prompt.prompt();
            }).then(function() {
                return prompt.userChoice;
            }).then(function() {
                button.hidden = true;
            }).catch(function() {
                button.hidden = true;
            }).finally(function() {
                button.disabled = false;
            });
        });

        window.addEventListener('appinstalled', function() {
            button.hidden = true;
            deferredPrompt = null;
        });
    }

    function initPrintButton() {
        document.querySelectorAll('[data-js-print]').forEach(function(button) {
            button.addEventListener('click', function() {
                window.print();
            });
        });
    }

    function initConsent() {
        const dialog = document.getElementById('cookie-preferences-modal');
        document.querySelectorAll('[data-js-cookie-preferences]').forEach(function(trigger) {
            trigger.addEventListener('click', function(event) {
                if (!dialog || typeof dialog.showModal !== 'function') return;
                event.preventDefault();
                dialog.showModal();
            });
        });

        function enhanceForm(form, afterSuccess) {
            form.addEventListener('submit', function(event) {
                event.preventDefault();
                fetch(form.action, {
                    method: 'POST',
                    body: new URLSearchParams(new FormData(form)),
                    credentials: 'same-origin',
                    headers: { 'Accept': 'text/html', 'Content-Type': 'application/x-www-form-urlencoded' }
                }).then(function(response) {
                    if (!response.ok) {
                        prepareSubmitRetry(form, response);
                        return;
                    }
                    afterSuccess();
                }).catch(function() {
                    prepareSubmitRetry(form);
                    setSubmitBusy(form, true);
                    form.submit();
                });
            });
        }

        document.querySelectorAll('#cookie-consent form[action]').forEach(function(form) {
            enhanceForm(form, function() { window.location.reload(); });
        });
        document.querySelectorAll('#cookie-preferences-save[action]').forEach(function(form) {
            enhanceForm(form, function() { window.location.reload(); });
        });
    }

    function initGalleryModals() {
        document.querySelectorAll('[data-js-modal-open]').forEach(function(trigger) {
            const dialog = document.getElementById(trigger.dataset.jsModalOpen);
            if (!dialog || typeof dialog.showModal !== 'function') return;
            trigger.addEventListener('click', function() {
                dialog.showModal();
            });
            dialog.addEventListener('click', function(event) {
                if (event.target === dialog) dialog.close();
            });
        });
    }

    function initHealthRefresh() {
        const countdownEl = document.querySelector('[data-js-health-countdown]');
        if (!countdownEl) return;
        let countdown = 30;
        window.setInterval(function() {
            countdown -= 1;
            countdownEl.textContent = String(countdown);
            if (countdown <= 0) window.location.reload();
        }, 1000);
    }

    // -------------------------------------------------------------------
    // Swipe gestures (IDEA.md "Mobile Responsive — Swipe gestures for
    // navigation"). On the manpage view, a horizontal swipe of more than
    // 60 px while not over a code block scrolls to the previous (right
    // swipe) or next (left swipe) heading — mirroring the [/] keys.
    // -------------------------------------------------------------------
    function initSwipe() {
        const manpage = document.querySelector('[data-js-manpage]');
        if (!manpage) return;
        // Don't bother attaching on devices without touch.
        if (!('ontouchstart' in window) && !navigator.maxTouchPoints) return;

        let startX = 0, startY = 0, started = false;
        manpage.addEventListener('touchstart', function(e) {
            if (e.touches.length !== 1) { started = false; return; }
            // Ignore swipes that begin inside a scrollable code block — they
            // belong to the horizontal pre.
            if (e.target.closest('pre')) { started = false; return; }
            const t = e.touches[0];
            startX = t.clientX;
            startY = t.clientY;
            started = true;
        }, { passive: true });

        manpage.addEventListener('touchend', function(e) {
            if (!started) return;
            started = false;
            const t = (e.changedTouches && e.changedTouches[0]) || null;
            if (!t) return;
            const dx = t.clientX - startX;
            const dy = t.clientY - startY;
            // Require dominantly horizontal motion >= 60 px.
            if (Math.abs(dx) < 60 || Math.abs(dx) <= Math.abs(dy)) return;
            jumpHeading(dx > 0 ? -1 : +1);
        }, { passive: true });
    }

    // -------------------------------------------------------------------
    // Compare page diff highlighting (IDEA.md "Compare Features").
    // For each option list across the rendered .compare-card cards,
    // tag the entry with .opt-common / .opt-specific based on which
    // platforms also list it. Platforms missing a given option get a
    // .opt-missing placeholder so the legend reads truthfully.
    // -------------------------------------------------------------------
    function initCompareDiff() {
        const grid = document.querySelector('[data-js-compare-grid]');
        if (!grid) return;
        const cards = Array.from(grid.querySelectorAll('[data-js-compare-card]'));
        if (cards.length < 2) return;

        // Collect option sets per platform.
        const sets = cards.map(c => {
            const items = Array.from(c.querySelectorAll('[data-js-compare-options] li'));
            return { card: c, opts: new Set(items.map(li => li.dataset.option || li.textContent.trim())), liByOpt: indexBy(items) };
        });
        // Union of all options.
        const all = new Set();
        sets.forEach(s => s.opts.forEach(o => all.add(o)));

        sets.forEach(({ opts, liByOpt }, i) => {
            // Mark each rendered option as common (in every set) or specific.
            opts.forEach(o => {
                const li = liByOpt[o];
                if (!li) return;
                const inAll = sets.every(s => s.opts.has(o));
                li.dataset.compareState = inAll ? 'common' : 'specific';
            });
            // Add a 'missing' placeholder for any option present elsewhere
            // but absent from this card, so the diff is symmetric.
            const ul = sets[i].card.querySelector('[data-js-compare-options]');
            if (!ul) return;
            all.forEach(o => {
                if (opts.has(o)) return;
                const li = document.createElement('li');
                li.className = 'compare-option';
                li.dataset.compareState = 'missing';
                li.dataset.option = o;
                li.textContent = o;
                ul.appendChild(li);
            });
        });
    }

    function indexBy(items) {
        const out = {};
        for (const li of items) {
            const k = li.dataset.option || li.textContent.trim();
            out[k] = li;
        }
        return out;
    }

    // -------------------------------------------------------------------
    // Bookmark tags (IDEA.md tags array). When you bookmark a page, an
    // inline editor under the star button accepts comma-separated tags
    // and persists them on the existing bookmark record.
    // -------------------------------------------------------------------
    function initBookmarkTags() {
        const star = document.querySelector('[data-js-bookmark]');
        if (!star) return;
        const wrap = document.createElement('div');
        wrap.className = 'bookmark-tags';
        wrap.hidden = true;
        const inp = document.createElement('input');
        inp.type = 'text';
        inp.placeholder = tr('tags_placeholder');
        inp.setAttribute('aria-label', tr('bookmark_tags_label'));
        const save = document.createElement('button');
        save.type = 'button';
        save.textContent = tr('save_tags');
        save.className = 'btn btn-sm';
        wrap.appendChild(inp);
        wrap.appendChild(save);
        star.parentElement.appendChild(wrap);

        function key() {
            return star.dataset.platform + '/' + star.dataset.section + '/' + star.dataset.name;
        }
        function render() {
            const map = getBookmarks();
            const b = map[key()];
            if (b) {
                wrap.hidden = false;
                inp.value = (b.tags || []).join(', ');
            } else {
                wrap.hidden = true;
            }
        }
        render();
        star.addEventListener('click', () => setTimeout(render, 0));
        save.addEventListener('click', function() {
            const map = getBookmarks();
            const k = key();
            if (!map[k]) return;
            map[k].tags = inp.value.split(',').map(s => s.trim()).filter(Boolean);
            saveBookmarks(map);
            save.textContent = '✓ ' + tr('saved');
            setTimeout(() => { save.textContent = tr('save_tags'); }, 1200);
        });
    }

    // -------------------------------------------------------------------
    // Translation "may be outdated" warning (IDEA.md i18n note). When the
    // page advertises X-Content-Language as non-English (handled by the
    // /api/v1/man/{lang}/.../ route) or the manpage element exposes
    // data-lang, surface a banner. Currently no translated content is
    // stored, but the affordance is in place per spec.
    // -------------------------------------------------------------------
    function initI18nStaleWarning() {
        const manpage = document.querySelector('[data-js-manpage][data-lang]');
        if (!manpage) return;
        const lang = manpage.getAttribute('data-lang');
        if (!lang || lang.toLowerCase() === 'en') return;
        const banner = document.createElement('aside');
        banner.className = 'i18n-stale-banner';
        banner.setAttribute('role', 'note');
        banner.textContent = tr('translation_stale', { lang: lang });
        manpage.insertBefore(banner, manpage.firstChild);
    }

    function initBookmarkManager(renderOnly = false) {
        const manager = document.querySelector('[data-js-bookmark-manager]');
        if (!manager) return;
        const list = manager.querySelector('[data-js-bookmarks-list]');
        const empty = manager.querySelector('[data-js-bookmarks-empty]');
        const exportButton = document.querySelector('[data-js-bookmarks-export]');
        const bundleButton = document.querySelector('[data-js-bookmarks-bundle]');
        const importForm = document.querySelector('[data-js-bookmarks-import]');
        if (importForm) importForm.closest('section').hidden = false;
        const status = document.querySelector('[data-js-bookmarks-status]');
        const removeLabel = manager.dataset.removeLabel || tr('remove');

        function render() {
            if (!list) return;
            list.replaceChildren();
            const records = bookmarkRecords(getBookmarks()).sort((a, b) => Date.parse(b.added) - Date.parse(a.added));
            if (empty) empty.hidden = records.length !== 0;
            records.forEach(function(bookmark) {
                const item = document.createElement('li');
                const link = document.createElement('a');
                link.href = appPath('/man/' + encodeURIComponent(bookmark.platform) + '/' + encodeURIComponent(bookmark.section) + '/' + encodeURIComponent(bookmark.name));
                link.textContent = bookmark.name + '(' + bookmark.section + ') · ' + bookmark.platform;
                const remove = document.createElement('button');
                remove.type = 'button';
                remove.className = 'btn btn-sm';
                remove.textContent = '×';
                remove.setAttribute('aria-label', removeLabel + ': ' + bookmark.name);
                remove.addEventListener('click', function() {
                    const current = getBookmarks();
                    delete current[bookmarkKey(bookmark.platform, bookmark.section, bookmark.name)];
                    saveBookmarks(current);
                    render();
                });
                item.append(link, remove);
                if (bookmark.tags && bookmark.tags.length) {
                    const tags = document.createElement('span');
                    tags.className = 'bookmark-tags-list';
                    tags.textContent = ' ' + bookmark.tags.join(', ');
                    item.appendChild(tags);
                }
                list.appendChild(item);
            });
        }

        render();
        if (renderOnly) return;

        const clear = manager.querySelector('[data-js-bookmarks-clear]');
        if (clear) {
            clear.hidden = false;
            clear.addEventListener('click', function() {
                if (!confirm(tr('remove_all_bookmarks'))) return;
                saveBookmarks({});
                render();
            });
        }
        if (exportButton) {
            exportButton.hidden = false;
            exportButton.addEventListener('click', function() {
                const file = new Blob([JSON.stringify(bookmarkRecords(getBookmarks()), null, 2)], { type: 'application/json' });
                const url = URL.createObjectURL(file);
                const download = document.createElement('a');
                download.href = url;
                download.download = 'casman-bookmarks.json';
                download.hidden = true;
                document.body.appendChild(download);
                download.click();
                download.remove();
                setTimeout(() => URL.revokeObjectURL(url), 0);
            });
        }
        if (bundleButton) {
            bundleButton.hidden = false;
            bundleButton.addEventListener('click', async function() {
                if (status) status.textContent = '';
                bundleButton.disabled = true;
                try {
                    const records = bookmarkRecords(getBookmarks()).sort((a, b) =>
                        a.platform.localeCompare(b.platform) || a.section.localeCompare(b.section) || a.name.localeCompare(b.name));
                    if (!records.length) throw new Error(tr('bookmarks_empty'));
                    const pages = new Array(records.length);
                    let nextPage = 0;
                    await Promise.all(Array.from({ length: Math.min(4, records.length) }, async function() {
                        while (nextPage < records.length) {
                            const index = nextPage++;
                            const bookmark = records[index];
                            const path = '/man/' + [bookmark.platform, bookmark.section, bookmark.name]
                                .map(encodeURIComponent).join('/');
                            const url = new URL(appPath(path), location.origin);
                            const response = await fetch(url.href, {
                                headers: { Accept: 'text/html' },
                                credentials: 'omit',
                                cache: 'no-store'
                            });
                            if (!response.ok || response.redirected || !response.headers.get('Content-Type')?.includes('text/html')) {
                                throw new Error(bookmark.name + '(' + bookmark.section + ') ' + tr('bookmarks_bundle_page_not_cached'));
                            }
                            const parsed = new DOMParser().parseFromString(await response.text(), 'text/html');
                            const pageElement = parsed.querySelector('[data-js-manpage]');
                            if (!pageElement) throw new Error(bookmark.name + '(' + bookmark.section + ') ' + tr('bookmarks_bundle_page_unavailable'));
                            pages[index] = { bookmark, lang: parsed.documentElement.lang || 'en', url, element: pageElement };
                        }
                    }));
                    const escapeHTML = value => String(value || '').replace(/[&<>"']/g, character => ({
                        '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'
                    })[character]);
                    const sections = pages.map(function(page, index) {
                        const id = 'page-' + index;
                        const content = page.element.cloneNode(true);
                        content.querySelectorAll('script,style,iframe,object,embed,form,link,meta,base,button,noscript,svg,video,audio,source,track').forEach(node => node.remove());
                        [content, ...content.querySelectorAll('*')].forEach(function(node) {
                            Array.from(node.attributes).forEach(function(attribute) {
                                if (/^on/i.test(attribute.name) || /^data-js-/i.test(attribute.name) || /^(style|srcset|poster|srcdoc|xlink:href)$/i.test(attribute.name)) {
                                    node.removeAttribute(attribute.name);
                                }
                            });
                            if (node.hasAttribute('href')) {
                                try {
                                    const target = new URL(node.getAttribute('href'), page.url);
                                    if (target.protocol === 'https:' || target.protocol === 'http:') node.setAttribute('href', target.href);
                                    else node.removeAttribute('href');
                                } catch (_) { node.removeAttribute('href'); }
                            }
                            if (node.hasAttribute('src') && !/^data:image\//i.test(node.getAttribute('src'))) node.removeAttribute('src');
                        });
                        const title = page.bookmark.name + '(' + page.bookmark.section + ') · ' + page.bookmark.platform;
                        content.id = id;
                        content.lang = page.lang;
                        return {
                            contents: '<li><a href="#' + id + '">' + escapeHTML(title) + '</a></li>',
                            page: '<article>' + content.outerHTML + '</article>'
                        };
                    });
                    const language = escapeHTML(document.documentElement.lang || 'en');
                    const book = '<!doctype html><html lang="' + language + '"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">' +
                        '<title>' + escapeHTML(tr('bookmarks_bundle_document_title')) + '</title><style>body{font:1rem/1.6 system-ui,sans-serif;max-width:70rem;margin:auto;padding:1.5rem}article{border-top:1px solid #888;margin-top:2rem;padding-top:1rem}pre{white-space:pre-wrap;overflow-wrap:anywhere}img{max-width:100%}</style></head><body>' +
                        '<h1>' + escapeHTML(tr('bookmarks_bundle_document_heading')) + '</h1><nav aria-label="' + escapeHTML(tr('bookmarks_bundle_contents')) + '"><ol>' + sections.map(section => section.contents).join('') +
                        '</ol></nav>' + sections.map(section => section.page).join('') + '</body></html>';
                    const file = new Blob([book], { type: 'text/html;charset=utf-8' });
                    const url = URL.createObjectURL(file);
                    const download = document.createElement('a');
                    download.href = url;
                    download.download = 'casman-bookmarked-pages.html';
                    download.hidden = true;
                    document.body.appendChild(download);
                    download.click();
                    download.remove();
                    setTimeout(() => URL.revokeObjectURL(url), 0);
                    if (status) status.textContent = manager.dataset.bundleReady || '';
                } catch (error) {
                    if (status) status.textContent = (manager.dataset.bundleError || '') + ': ' + error.message;
                } finally {
                    bundleButton.disabled = false;
                }
            });
        }
        if (importForm) importForm.addEventListener('submit', async function(event) {
            event.preventDefault();
            if (status) status.textContent = '';
            try {
                const response = await fetch(importForm.action, { method: 'POST', body: new FormData(importForm), credentials: 'same-origin' });
                if (!response.ok) throw new Error('Import failed');
                const imported = decodeBookmarkRecords(await response.json());
                const merged = getBookmarks();
                imported.forEach(function(bookmark) {
                    merged[bookmarkKey(bookmark.platform, bookmark.section, bookmark.name)] = bookmark;
                });
                saveBookmarks(merged);
                render();
                if (status) status.textContent = manager.dataset.importedMessage || '';
                importForm.reset();
                setSubmitBusy(importForm, false);
            } catch (_) {
                if (status) status.textContent = tr('parse_bookmarks_error');
                prepareSubmitRetry(importForm);
            }
        });
        document.addEventListener('casman:bookmarks-changed', render);
    }

    // -------------------------------------------------------------------
    // Table-of-Contents sidebar built from the rendered manpage's H2
    // headings. Sticky on desktop; collapsible on narrow screens.
    // -------------------------------------------------------------------
    function initToC() {
        const manpage = document.querySelector('[data-js-manpage]');
        if (!manpage) return;
        const headings = manpage.querySelectorAll('[data-js-manpage-content] h1, [data-js-manpage-content] h2, [data-js-synopsis] h2');
        if (headings.length < 2) return;
        const sidebar = manpage.querySelector('.toc-sidebar');
        const toggle = sidebar && sidebar.querySelector('.toc-toggle');
        const list = sidebar && sidebar.querySelector('.toc-list');
        if (!sidebar || !toggle || !list) return;

        headings.forEach((h, i) => {
            if (!h.id) {
                h.id = 'sec-' + (h.textContent || ('s' + i)).toLowerCase()
                    .replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '') || ('sec-' + i);
            }
        });

        toggle.addEventListener('click', function() {
            const open = !list.hidden;
            list.hidden = open;
            toggle.setAttribute('aria-expanded', open ? 'false' : 'true');
        });

        // Highlight currently scrolled-into-view section.
        const links = list.querySelectorAll('a');
        function update() {
            let active = null;
            const top = window.scrollY + 120;
            headings.forEach(h => {
                if (h.offsetTop <= top) active = h.id;
            });
            links.forEach(a => {
                if (a.dataset.jsTocTarget === active) a.setAttribute('aria-current', 'location');
                else a.removeAttribute('aria-current');
            });
        }
        window.addEventListener('scroll', update, { passive: true });
        update();
    }

    // -------------------------------------------------------------------
    // Copy buttons:
    //   * each <pre> gets a "Copy" button that copies its text content
    //   * each h2/h3 in the manpage gets a "🔗" button that copies the
    //     heading-anchored URL (#id) per IDEA.md "Copy link to section"
    //   * the manpage header gets a "Copy page" button that copies the
    //     whole rendered text content
    // -------------------------------------------------------------------
    function initCopyButtons() {
        document.querySelectorAll('[data-js-copy][data-copy]').forEach(btn => {
            if (!btn.dataset.copiedLabel) btn.dataset.copiedLabel = appConfig && appConfig.dataset.copiedLabel || tr('copied');
            if (!btn.hasAttribute('aria-live')) btn.setAttribute('aria-live', 'polite');
            btn.addEventListener('click', () => copyText(visibleCopyText(btn), btn));
            btn.hidden = false;
        });
        document.querySelectorAll('[data-js-copy-visible]').forEach(btn => {
            const container = btn.closest('.copy-control');
            const value = container && container.querySelector('.copy-value');
            if (!value) return;
            if (!btn.dataset.copiedLabel) btn.dataset.copiedLabel = appConfig && appConfig.dataset.copiedLabel || tr('copied');
            if (!btn.hasAttribute('aria-live')) btn.setAttribute('aria-live', 'polite');
            btn.addEventListener('click', () => copyText(value.innerText, btn));
            btn.hidden = false;
        });
        const manpage = document.querySelector('[data-js-manpage]');
        if (!manpage) return;

        manpage.querySelectorAll('pre').forEach(pre => {
            if (pre.querySelector('[data-js-copy]')) return;
            const btn = document.createElement('button');
            btn.type = 'button';
            btn.className = 'copy-btn';
            btn.dataset.jsCopy = '';
            btn.dataset.copiedLabel = appConfig && appConfig.dataset.copiedLabel || tr('copied');
            btn.setAttribute('aria-live', 'polite');
            btn.append(copyIcon(), copyLabel());
            btn.querySelector('.copy-text').textContent = tr('copy');
            btn.setAttribute('aria-label', tr('copy_code'));
            btn.addEventListener('click', () => copyText(pre.innerText, btn));
            const codeBlock = pre.parentElement && pre.parentElement.classList.contains('code-block') ? pre.parentElement : null;
            if (codeBlock) {
                if (codeBlock.querySelector('[data-js-copy]')) return;
                codeBlock.appendChild(btn);
                return;
            }
            const wrapper = document.createElement('div');
            wrapper.className = 'code-block';
            pre.parentNode.insertBefore(wrapper, pre);
            wrapper.append(pre, btn);
        });

        manpage.querySelectorAll('[data-js-manpage-content] h2, [data-js-manpage-content] h3').forEach(h => {
            if (h.querySelector('[data-js-copy-link]')) return;
            const target = h.id ? h : h.closest('[id]');
            if (!target) return;
            const a = document.createElement('button');
            a.type = 'button';
            a.className = 'copy-link';
            a.dataset.jsCopyLink = '';
            a.dataset.copiedLabel = appConfig && appConfig.dataset.copiedLabel || tr('copied');
            a.setAttribute('aria-live', 'polite');
            a.append(copyIcon('🔗'), copyLabel());
            a.querySelector('.copy-text').textContent = tr('copy');
            a.setAttribute('aria-label', tr('copy_link_to', { section: h.textContent || tr('section') }));
            a.addEventListener('click', function(e) {
                e.preventDefault();
                const url = location.origin + location.pathname + '#' + target.id;
                copyText(url, a);
            });
            h.appendChild(a);
        });

        const actions = manpage.querySelector('[data-js-page-actions]');
        if (actions && !actions.querySelector('[data-js-copy-page]')) {
            const btn = document.createElement('button');
            btn.type = 'button';
            btn.className = 'btn btn-sm copy-btn';
            btn.dataset.jsCopyPage = '';
            btn.dataset.copiedLabel = appConfig && appConfig.dataset.copiedLabel || tr('copied');
            btn.setAttribute('aria-live', 'polite');
            btn.append(copyIcon(), copyLabel());
            btn.querySelector('.copy-text').textContent = tr('copy_page');
            btn.setAttribute('aria-label', tr('copy_page'));
            btn.addEventListener('click', () => {
                const content = manpage.querySelector('[data-js-manpage-content]');
                copyText(content ? content.innerText : manpage.innerText, btn);
            });
            actions.appendChild(btn);
        }
    }

    function visibleCopyText(btn) {
        const container = btn.closest('.code-block');
        const value = container && container.querySelector('.copy-value, .code-content, pre code, pre');
        return value ? value.innerText : '';
    }

    function copyIcon(value = '📋') {
        const icon = document.createElement('span');
        icon.className = 'copy-icon';
        icon.setAttribute('aria-hidden', 'true');
        icon.textContent = value;
        return icon;
    }

    function copyLabel() {
        const label = document.createElement('span');
        label.className = 'copy-text';
        return label;
    }

    function copyText(text, btn) {
        if (navigator.clipboard && navigator.clipboard.writeText) {
            navigator.clipboard.writeText(text).then(() => showCopyFeedback(btn, true)).catch(() => fallback(text, btn));
        } else {
            fallback(text, btn);
        }
    }

    function fallback(text, btn) {
        const ta = document.createElement('textarea');
        ta.value = text;
        ta.className = 'clipboard-fallback';
        document.body.appendChild(ta);
        ta.select();
        let copied = false;
        try { copied = document.execCommand('copy'); } catch (_) {}
        document.body.removeChild(ta);
        showCopyFeedback(btn, copied);
    }

    function showCopyFeedback(btn, copied) {
        const icon = btn.querySelector('.copy-icon');
        const label = btn.querySelector('.copy-text');
        const message = copied ? (btn.dataset.copiedLabel || tr('copied')) : tr('copy_failed');
        const originalIcon = icon && icon.textContent;
        const originalLabel = label && label.textContent;
        const originalText = !icon && !label ? btn.textContent : '';
        const originalAriaLabel = btn.getAttribute('aria-label');
        if (icon) icon.textContent = copied ? '✓' : '✗';
        if (label) label.textContent = message;
        if (!icon && !label) btn.textContent = (copied ? '✓ ' : '✗ ') + message;
        if (originalAriaLabel !== null) btn.setAttribute('aria-label', message);
        if (copied) btn.classList.add('is-copied');
        setTimeout(() => {
            if (icon) icon.textContent = originalIcon;
            if (label) label.textContent = originalLabel;
            if (!icon && !label) btn.textContent = originalText;
            if (originalAriaLabel !== null) btn.setAttribute('aria-label', originalAriaLabel);
            btn.classList.remove('is-copied');
        }, 2000);
    }

    // -------------------------------------------------------------------
    // Cross-reference hover preview: hovering a SEE ALSO link fetches
    // /api/v1/whatis/{name} and shows a tooltip with the one-line
    // description. Per IDEA.md "Cross-references — Hover preview".
    // -------------------------------------------------------------------
    function initSeeAlsoPreview() {
        const seeAlso = document.querySelector('[data-js-see-also]');
        if (!seeAlso) return;
        const cache = new Map();
        let tip = null;
        let hideTimer = null;

        function ensureTip() {
            if (tip) return tip;
            tip = document.createElement('div');
            tip.className = 'whatis-tooltip';
            tip.setAttribute('role', 'tooltip');
            tip.hidden = true;
            return tip;
        }

        function showTip(text, target) {
            const t = ensureTip();
            t.textContent = text;
            target.appendChild(t);
            t.hidden = false;
        }
        function hideTip() {
            if (tip) { tip.hidden = true; tip.remove(); }
        }

        seeAlso.addEventListener('mouseover', function(e) {
            const a = e.target.closest('a');
            if (!a || !a.href) return;
            // SEE ALSO links look like /man/{platform}/{section}/{name} or /man/{section}/{name}
            const parts = a.getAttribute('href').split('/');
            const name = parts[parts.length - 1];
            if (!name) return;
            clearTimeout(hideTimer);
            if (cache.has(name)) {
                showTip(cache.get(name), a);
                return;
            }
            fetch(appPath('/api/v1/whatis/' + encodeURIComponent(name)), { headers: { Accept: 'application/json' } })
                .then(r => r.ok ? r.json() : null)
                .then(data => {
                    if (!data || !data.length) return;
                    const first = data[0];
                    const text = (first.name || name) + '(' + (first.section || '?') + ') — ' + (first.title || '');
                    cache.set(name, text);
                    if (a.matches(':hover')) showTip(text, a);
                })
                .catch(() => {});
        });
        seeAlso.addEventListener('mouseout', function(e) {
            const a = e.target.closest('a');
            if (!a) return;
            hideTimer = setTimeout(hideTip, 200);
        });
    }

    function escapeHTML(s) {
        return String(s).replace(/[&<>"']/g, c => ({
            '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'
        }[c]));
    }
    function escapeAttr(s) { return escapeHTML(s); }

    // -------------------------------------------------------------------
    // Recent searches (LRU, max 10) — surfaced in the focus-time dropdown.
    // -------------------------------------------------------------------
    function getRecentSearches() {
        try {
            const raw = JSON.parse(localStorage.getItem('casman_recent_searches') || '[]');
            return Array.isArray(raw) ? raw.slice(0, 10) : [];
        } catch(_) { return []; }
    }
    function addRecentSearch(q) {
        const list = getRecentSearches().filter(x => x !== q);
        list.unshift(q);
        try { localStorage.setItem('casman_recent_searches', JSON.stringify(list.slice(0, 10))); } catch(_) {}
    }

    // Search functionality. Per IDEA.md "Search Box" + "Autocomplete
    // Dropdown": focus shows recent searches (localStorage) and popular
    // pages (/api/v1/popular); typing fetches autocomplete; the dropdown
    // supports arrow-key navigation + Enter to select; an explicit
    // "Search all for X" row routes to /search?q=...; the form submit
    // records the query into the recent-searches LRU.
    function initSearch() {
        const searchInput = document.querySelector('[data-js-search]');
        if (!searchInput) return;
        const form = searchInput.closest('form');

        let autocompleteTimeout;
        let popularCache = null;

        searchInput.addEventListener('input', function() {
            clearTimeout(autocompleteTimeout);
            const query = this.value.trim();
            if (query.length === 0) {
                showSearchOnFocus(searchInput);
                return;
            }
            if (query.length < 2) {
                hideAutocomplete();
                return;
            }
            autocompleteTimeout = setTimeout(() => fetchAutocomplete(query, searchInput), 150);
        });

        searchInput.addEventListener('focus', function() {
            if (!this.value.trim()) showSearchOnFocus(searchInput);
        });

        searchInput.addEventListener('keydown', function(e) {
            const dropdown = document.querySelector('[data-js-autocomplete-list]');
            if (e.key === 'Escape') { hideAutocomplete(); return; }
            if (!dropdown || dropdown.hidden) return;
            const items = Array.from(dropdown.querySelectorAll('[data-js-autocomplete-item]'));
            if (items.length === 0) return;
            const cur = items.findIndex(i => i.getAttribute('aria-selected') === 'true');

            if (e.key === 'ArrowDown') {
                e.preventDefault();
                const next = (cur < 0 ? 0 : (cur + 1) % items.length);
                items.forEach(i => i.setAttribute('aria-selected', 'false'));
                items[next].setAttribute('aria-selected', 'true');
                items[next].scrollIntoView({ block: 'nearest' });
            } else if (e.key === 'ArrowUp') {
                e.preventDefault();
                const next = (cur <= 0 ? items.length - 1 : cur - 1);
                items.forEach(i => i.setAttribute('aria-selected', 'false'));
                items[next].setAttribute('aria-selected', 'true');
                items[next].scrollIntoView({ block: 'nearest' });
            } else if (e.key === 'Enter' && cur >= 0) {
                e.preventDefault();
                items[cur].click();
            }
        });

        document.addEventListener('click', function(e) {
            if (!e.target.closest('[data-js-search-form]')) {
                hideAutocomplete();
            }
        });

        if (form) {
            form.addEventListener('submit', function() {
                const q = (searchInput.value || '').trim();
                if (q) addRecentSearch(q);
            });
        }

        function showSearchOnFocus(input) {
            const recent = getRecentSearches();
            if (popularCache) {
                renderFocusDropdown(input, recent, popularCache);
            } else {
                fetch(appPath('/api/v1/popular'))
                    .then(r => r.ok ? r.json() : [])
                    .then(data => {
                        popularCache = Array.isArray(data) ? data.slice(0, 8) : [];
                        renderFocusDropdown(input, recent, popularCache);
                    })
                    .catch(() => renderFocusDropdown(input, recent, []));
            }
        }
    }

    function renderFocusDropdown(input, recent, popular) {
        if (!recent.length && !popular.length) {
            hideAutocomplete();
            return;
        }
        const items = [];
        if (recent.length) {
            items.push('<div class="autocomplete-section">' + trHTML('recent_searches') + '</div>');
            for (const q of recent) {
                items.push('<a class="autocomplete-item" data-js-autocomplete-item data-js-recent-query="' + escapeAttr(q) + '" role="option" aria-selected="false" href="' + escapeAttr(appPath('/search?q=' + encodeURIComponent(q))) + '">'
                          + '<span class="autocomplete-name">' + escapeHTML(q) + '</span></a>');
            }
        }
        if (popular.length) {
            items.push('<div class="autocomplete-section">' + trHTML('popular_pages') + '</div>');
            for (const p of popular) {
                const url = appPath('/man/' + encodeURIComponent(p.platform || '') + '/' + encodeURIComponent(p.section || '') + '/' + encodeURIComponent(p.name || ''));
                items.push('<a class="autocomplete-item" data-js-autocomplete-item role="option" aria-selected="false" href="' + url + '">'
                          + '<span class="autocomplete-name">' + escapeHTML(p.name || '') + '(' + escapeHTML(p.section || '') + ')</span>'
                          + '<span class="autocomplete-platform">' + escapeHTML(p.platform || '') + '</span></a>');
            }
        }
        renderAutocompleteList(input, items.join(''));
    }

    function fetchAutocomplete(query, input) {
        fetch(appPath('/api/v1/autocomplete?q=' + encodeURIComponent(query)))
            .then(response => response.json())
            .then(data => {
                if (data.suggestions && data.suggestions.length > 0) {
                    showAutocomplete(data.suggestions, query, input);
                } else {
                    showSearchAllOnly(query, input);
                }
            })
            .catch(() => showSearchAllOnly(query, input));
    }

    function showSearchAllOnly(query, input) {
        const html = '<a class="autocomplete-item autocomplete-search-all" data-js-autocomplete-item role="option" aria-selected="false" href="' + escapeAttr(appPath('/search?q=' + encodeURIComponent(query))) + '">'
                   + '🔎 ' + trHTML('search_all', { query: query }) + '</a>';
        renderAutocompleteList(input || document.querySelector('[data-js-search]'), html);
    }

    function renderAutocompleteList(input, html) {
        let dropdown = document.querySelector('[data-js-autocomplete-list]');
        if (!dropdown) {
            dropdown = document.createElement('div');
            dropdown.className = 'autocomplete-dropdown';
            dropdown.dataset.jsAutocompleteList = '';
            dropdown.hidden = true;
            dropdown.setAttribute('role', 'listbox');
            const label = input && input.labels && input.labels[0];
            if (label) {
                if (!label.id) label.id = 'autocomplete-search-label';
                dropdown.setAttribute('aria-labelledby', label.id);
            } else if (input && (input.getAttribute('aria-label') || input.placeholder)) {
                dropdown.setAttribute('aria-label', input.getAttribute('aria-label') || input.placeholder);
            }
            const searchBox = (input && input.closest('[data-js-search-form]')) || document.body;
            searchBox.dataset.jsHasAutocomplete = '';
            searchBox.appendChild(dropdown);
        }
        dropdown.innerHTML = html;
        dropdown.hidden = false;
    }

    // showAutocomplete renders the suggestions list and appends a
    // "Search all for X" affordance per IDEA.md.
    function showAutocomplete(suggestions, query, input) {
        const items = suggestions.map(s =>
            '<a href="' + escapeAttr(appPath(s.url)) + '" class="autocomplete-item" data-js-autocomplete-item role="option" aria-selected="false">'
            + '<span class="autocomplete-name">' + escapeHTML(s.name) + '(' + escapeHTML(s.section) + ')</span>'
            + '<span class="autocomplete-platform">' + escapeHTML(s.platform) + '</span></a>'
        );
        if (query) {
            items.push('<a class="autocomplete-item autocomplete-search-all" data-js-autocomplete-item role="option" aria-selected="false" href="' + escapeAttr(appPath('/search?q=' + encodeURIComponent(query))) + '">'
                       + '🔎 ' + trHTML('search_all', { query: query }) + '</a>');
        }
        renderAutocompleteList(input || document.querySelector('[data-js-search]'), items.join(''));
    }

    function hideAutocomplete() {
        const dropdown = document.querySelector('[data-js-autocomplete-list]');
        if (dropdown) {
            dropdown.hidden = true;
        }
    }

    // Bookmark functionality
    function initBookmarks() {
        const bookmarkBtn = document.querySelector('[data-js-bookmark]');
        if (!bookmarkBtn) return;

        bookmarkBtn.addEventListener('click', function() {
            const name = this.dataset.name;
            const section = this.dataset.section;
            const platform = this.dataset.platform;

            toggleBookmark(name, section, platform, this);
        });
        bookmarkBtn.hidden = false;
    }

    function toggleBookmark(name, section, platform, btn) {
        const bookmarks = getBookmarks();
        const key = bookmarkKey(platform, section, name);

        if (bookmarks[key]) {
            delete bookmarks[key];
            btn.textContent = '☆ ' + tr('bookmark');
            btn.setAttribute('aria-pressed', 'false');
        } else {
            bookmarks[key] = { name, section, platform, added: new Date().toISOString(), tags: [] };
            btn.textContent = '★ ' + tr('bookmarked');
            btn.setAttribute('aria-pressed', 'true');
        }

        saveBookmarks(bookmarks);
    }

    function getBookmarks() {
        try {
            const records = decodeBookmarkRecords(JSON.parse(localStorage.getItem('casman_bookmarks') || '[]'));
            const bookmarks = {};
            records.forEach(bookmark => {
                bookmarks[bookmarkKey(bookmark.platform, bookmark.section, bookmark.name)] = bookmark;
            });
            return bookmarks;
        } catch {
            return {};
        }
    }

    function decodeBookmarkRecords(value) {
        const records = Array.isArray(value) ? value : (value && typeof value === 'object' ? Object.values(value) : []);
        return records.filter(bookmark => bookmark && typeof bookmark === 'object'
            && typeof bookmark.name === 'string'
            && typeof bookmark.section === 'string'
            && typeof bookmark.platform === 'string').map(bookmark => {
            let added = bookmark.added;
            if (typeof added === 'number') {
                const timestamp = new Date(added);
                added = Number.isNaN(timestamp.getTime()) ? '' : timestamp.toISOString();
            }
            if (typeof added !== 'string' || Number.isNaN(Date.parse(added))) added = new Date().toISOString();
            return {
                name: bookmark.name,
                section: bookmark.section,
                platform: bookmark.platform,
                added: new Date(added).toISOString(),
                tags: Array.isArray(bookmark.tags) ? bookmark.tags.filter(tag => typeof tag === 'string') : []
            };
        });
    }

    function bookmarkRecords(bookmarks) {
        return decodeBookmarkRecords(bookmarks);
    }

    function bookmarkKey(platform, section, name) {
        return `${platform}/${section}/${name}`;
    }

    function saveBookmarks(bookmarks) {
        localStorage.setItem('casman_bookmarks', JSON.stringify(bookmarkRecords(bookmarks)));
        document.dispatchEvent(new Event('casman:bookmarks-changed'));
    }

    function isBookmarked(name, section, platform) {
        const bookmarks = getBookmarks();
        return !!bookmarks[`${platform}/${section}/${name}`];
    }

    // History functionality
    function initHistory() {
        // Track page view if on man page
        const manpageEl = document.querySelector('[data-js-manpage]');
        if (manpageEl) {
            const name = manpageEl.dataset.name;
            const section = manpageEl.dataset.section;
            const platform = manpageEl.dataset.platform;
            const title = document.querySelector('[data-js-manpage] h1')?.textContent || name;

            if (name && section && platform && isHistoryEnabled()) {
                addToHistory(name, section, platform, title);
            }
        }
    }

    function addToHistory(name, section, platform, title) {
        const history = getHistory();
        const key = `${platform}/${section}/${name}`;

        // Remove if already exists (to move to front)
        const filtered = history.filter(h => h.key !== key);

        // Add to front
        filtered.unshift({
            key,
            name,
            section,
            platform,
            title,
            viewed: Date.now()
        });

        // Keep only last 50
        const maxHistory = getHistoryMax();
        const trimmed = filtered.slice(0, maxHistory);

        localStorage.setItem('casman_history', JSON.stringify(trimmed));
    }

    function getHistory() {
        try {
            return JSON.parse(localStorage.getItem('casman_history') || '[]');
        } catch {
            return [];
        }
    }

    function clearHistory() {
        localStorage.setItem('casman_history', '[]');
    }

    function isHistoryEnabled() {
        return localStorage.getItem('casman_history_enabled') !== 'false';
    }

    function setHistoryEnabled(enabled) {
        localStorage.setItem('casman_history_enabled', enabled ? 'true' : 'false');
    }

    function getHistoryMax() {
        const max = parseInt(localStorage.getItem('casman_history_max') || '50', 10);
        return isNaN(max) ? 50 : max;
    }

    function setHistoryMax(max) {
        localStorage.setItem('casman_history_max', String(Math.max(1, Math.min(200, max))));
    }

    // Keyboard shortcuts. Per IDEA.md "Keyboard Navigation".
    //   /  or Ctrl+K  → focus search
    //   h            → home
    //   b            → browse
    //   j / k        → scroll down / up (vim style)
    //   gg / G       → top / bottom
    //   [ / ]        → previous / next H2 in manpage
    //   ?            → keyboard help modal
    //   Esc          → close modals
    function initKeyboardShortcuts() {
        let lastG = 0;
        const inInput = el => el && (el.tagName === 'INPUT' || el.tagName === 'TEXTAREA' || el.isContentEditable);

        document.addEventListener('keydown', function(e) {
            // Ctrl+K / Cmd+K: focus search even from inside inputs.
            if (e.key === 'k' && (e.ctrlKey || e.metaKey)) {
                e.preventDefault();
                const si = document.querySelector('[data-js-search]');
                if (si) { si.focus(); si.select(); }
                return;
            }
            if (inInput(e.target)) return;

            switch (e.key) {
                case '/': {
                    e.preventDefault();
                    const si = document.querySelector('[data-js-search]');
                    if (si) si.focus();
                    return;
                }
                case 'h':
                    if (!e.ctrlKey && !e.metaKey && !e.altKey) {
                        window.location.href = appPath('/');
                    }
                    return;
                case 'b':
                    if (!e.ctrlKey && !e.metaKey && !e.altKey) {
                        window.location.href = appPath('/browse');
                    }
                    return;
                case '?':
                    showKeyboardHelp();
                    return;
                case 'Escape':
                    closeModals();
                    return;
                case 'j':
                    e.preventDefault();
                    window.scrollBy({ top: window.innerHeight * 0.1, behavior: 'smooth' });
                    return;
                case 'k':
                    e.preventDefault();
                    window.scrollBy({ top: -window.innerHeight * 0.1, behavior: 'smooth' });
                    return;
                case 'g': {
                    const now = Date.now();
                    if (now - lastG < 400) {
                        e.preventDefault();
                        window.scrollTo({ top: 0, behavior: 'smooth' });
                        lastG = 0;
                    } else {
                        lastG = now;
                    }
                    return;
                }
                case 'G':
                    e.preventDefault();
                    window.scrollTo({ top: document.documentElement.scrollHeight, behavior: 'smooth' });
                    return;
                case '[':
                    e.preventDefault();
                    jumpHeading(-1);
                    return;
                case ']':
                    e.preventDefault();
                    jumpHeading(+1);
                    return;
            }
        });
    }

    function jumpHeading(dir) {
        const headings = Array.from(document.querySelectorAll('[data-js-manpage] h1, [data-js-manpage] h2, [data-js-synopsis] h2, [data-js-manpage-content] h2, [data-js-manpage-content] h3'));
        if (!headings.length) return;
        const top = window.scrollY + 80;
        let target = null;
        if (dir > 0) {
            target = headings.find(h => h.offsetTop > top + 4);
        } else {
            for (let i = headings.length - 1; i >= 0; i--) {
                if (headings[i].offsetTop < top - 4) { target = headings[i]; break; }
            }
        }
        if (target) target.scrollIntoView({ behavior: 'smooth', block: 'start' });
    }

    function showKeyboardHelp() {
        let modal = document.querySelector('[data-js-keyboard-help]');
        if (modal) {
            modal.hidden = false;
            return;
        }

        modal = document.createElement('div');
        modal.className = 'modal';
        modal.dataset.jsKeyboardHelp = '';
        modal.hidden = false;
        modal.innerHTML = `
            <div class="modal-body">
                <h2>${trHTML('keyboard_shortcuts')}</h2>
                <dl>
                    <dt><kbd>/</kbd> or <kbd>Ctrl</kbd>+<kbd>K</kbd></dt>
                    <dd>${trHTML('focus_search')}</dd>
                    <dt><kbd>h</kbd></dt>
                    <dd>${trHTML('go_home')}</dd>
                    <dt><kbd>b</kbd></dt>
                    <dd>${trHTML('go_browse')}</dd>
                    <dt><kbd>j</kbd> / <kbd>k</kbd></dt>
                    <dd>${trHTML('scroll_down_up')}</dd>
                    <dt><kbd>g</kbd> <kbd>g</kbd> / <kbd>G</kbd></dt>
                    <dd>${trHTML('top_bottom')}</dd>
                    <dt><kbd>[</kbd> / <kbd>]</kbd></dt>
                    <dd>${trHTML('previous_next_section')}</dd>
                    <dt><kbd>?</kbd></dt>
                    <dd>${trHTML('show_help')}</dd>
                    <dt><kbd>Esc</kbd></dt>
                    <dd>${trHTML('close_modal')}</dd>
                </dl>
                <button class="btn" type="button" data-js-close-keyboard-help>${trHTML('close')}</button>
            </div>
        `;
        document.body.appendChild(modal);
        modal.querySelector('[data-js-close-keyboard-help]').addEventListener('click', function() {
            modal.hidden = true;
        });
    }

    function closeModals() {
        document.querySelectorAll('[data-js-keyboard-help]').forEach(m => {
            m.hidden = true;
        });
    }

    // Expose for external use
    window.casman = {
        getBookmarks,
        isBookmarked,
        toggleBookmark,
        getHistory,
        clearHistory,
        isHistoryEnabled,
        setHistoryEnabled,
        getHistoryMax,
        setHistoryMax
    };
})();

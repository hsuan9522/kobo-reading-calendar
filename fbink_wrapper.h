#ifndef KOBO_FBINK_WRAPPER_H
#define KOBO_FBINK_WRAPPER_H

typedef struct krc_fbink_session krc_fbink_session;

krc_fbink_session* krc_fbink_open(const char* path);
int krc_fbink_get_screen_size(krc_fbink_session* session, unsigned int* width, unsigned int* height);
int krc_fbink_dump(krc_fbink_session* session);
int krc_fbink_restore(krc_fbink_session* session);
int krc_fbink_free_dump(krc_fbink_session* session);
int krc_fbink_print_image(krc_fbink_session* session, const char* path);
int krc_fbink_print_image_full(krc_fbink_session* session, const char* path);
int krc_fbink_wait(krc_fbink_session* session);
int krc_fbink_watch_mark(krc_fbink_session* session, int x, int y, int width, int height);
int krc_fbink_watch_changed(krc_fbink_session* session);
void krc_fbink_watch_clear(krc_fbink_session* session);
void krc_fbink_close(krc_fbink_session* session);

#endif

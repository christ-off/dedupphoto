# Photo Deduplicator

Finds photos in a library that are visually the same, so the owner can remove the redundant copies safely.

## Language

**Duplicate**:
A photo that is visually the same as another photo in the library, even if it was resized, re-compressed or re-encoded.
_Avoid_: Copy, identical image, hash match

**Duplicate Group**:
A set of two or more photos that are all **Duplicates** of each other.
_Avoid_: Hash group, cluster, set

**Keeper**:
The one photo in a **Duplicate Group** that is kept when the others are removed.
_Avoid_: Original, master, survivor

**Trash Bin**:
The place removed photos go instead of being deleted, laid out with the same folder structure they had in the library so they can be restored.
_Avoid_: Recycle bin, trash folder, archive

**Capture Date**:
The date and time a photo was taken, as recorded inside the photo itself (its EXIF original date/time). A photo without one has no Capture Date; the date of the file on disk is never used in its place.
_Avoid_: Creation date, created, taken date, file date

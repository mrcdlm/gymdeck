-- Gehen, Crosstrainer usw. sind jetzt eigene Arten. Bisher standen sie als „Sonstige“ mit dem Namen in der Notiz.
UPDATE cardio SET note = '', type = CASE lower(trim(note))
    WHEN 'gehen' THEN 'walk'
    WHEN 'wandern' THEN 'hike'
    WHEN 'crosstrainer' THEN 'elliptical'
    WHEN 'rudern' THEN 'row'
    WHEN 'treppensteigen' THEN 'stairs'
END
WHERE type = 'other' AND lower(trim(note)) IN ('gehen', 'wandern', 'crosstrainer', 'rudern', 'treppensteigen');
